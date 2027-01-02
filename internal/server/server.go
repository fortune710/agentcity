package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// shutdownTimeout is how long requests in progress get to finish.
const shutdownTimeout = 10 * time.Second

type redisPinger struct{ client *redis.Client }

func (p redisPinger) Ping(ctx context.Context) error { return p.client.Ping(ctx).Err() }

// redisLog sends what the Redis client reports to the structured log.
type redisLog struct{ log *zap.Logger }

func (l redisLog) Printf(_ context.Context, format string, v ...any) {
	l.log.Warn("server.redis_client", zap.String("event", "server.redis_client"),
		zap.String("detail", fmt.Sprintf(format, v...)))
}

func openRedis(ctx context.Context, url string) (*redis.Client, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, errors.New("REDIS_URL is not a redis:// or rediss:// address") // err quotes the value
	}
	opts.ContextTimeoutEnabled = true // so that a deadline also bounds a hung connection
	client := redis.NewClient(opts)
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return client, nil
}

// Run serves the API until ctx ends, then finishes the requests in progress.
func Run(ctx context.Context, cfg Config, log *zap.Logger) error {
	ctx = logging.IntoContext(ctx, log)
	redis.SetLogger(redisLog{log})
	store, err := Connect(ctx, cfg.MongoURI, cfg.MongoDatabase)
	if err != nil {
		return err
	}
	defer func() {
		closing, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		_ = store.Close(closing)
	}()
	cache, err := openRedis(ctx, cfg.RedisURL)
	if err != nil {
		return err
	}
	defer func() { _ = cache.Close() }()
	if err := store.EnsureIndexes(ctx); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", ":"+strconv.Itoa(cfg.Port))
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	app := &GitHubApp{
		ClientID: cfg.GitHubClientID, ClientSecret: cfg.GitHubClientSecret,
		APIURL: cfg.GitHubAPIURL, WebURL: cfg.GitHubURL,
	}
	hub, err := NewPresenceHub(ctx, cache, log)
	if err != nil {
		_ = listener.Close()
		return err
	}
	// Shutting down waits for requests, not for the connections they became.
	defer hub.Close()
	return serveUntil(ctx, log, listener, NewHandler(Deps{
		Log: log, Mongo: store, Redis: redisPinger{cache}, Users: store, Cities: store, Sync: store, Sharing: store, Members: store,
		Presence:      hub,
		Limiter:       redisLimiter{client: cache, limit: requestsPerWindow, window: requestWindow},
		SessionSecret: []byte(cfg.SessionSecret), TrustedProxies: cfg.TrustedProxies,
		Accounts: store, GitHubClientID: cfg.GitHubClientID,
		SignIns:    redisLimiter{client: cache, limit: signInsPerWindow, window: requestWindow},
		Limits:     cfg.Limits,
		Writes:     redisLimiter{client: cache, limit: int64(cfg.Limits.UserWrites), window: requestWindow},
		CityWrites: redisLimiter{client: cache, limit: int64(cfg.Limits.CityWrites), window: requestWindow},
		GitHub:     app, Web: app, PublicURL: cfg.PublicURL,
	}))
}

func serveUntil(ctx context.Context, log *zap.Logger, listener net.Listener, handler http.Handler) error {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	log.Info("server.started", zap.String("event", "server.started"), zap.String("address", listener.Addr().String()))
	select {
	case err := <-done:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	closing, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(closing); err != nil {
		return fmt.Errorf("shut down: %w", err)
	}
	log.Info("server.stopped", zap.String("event", "server.stopped"))
	return nil
}

// Healthcheck asks the server on this machine whether it is healthy.
func Healthcheck(ctx context.Context, port int) error {
	ctx, cancel := context.WithTimeout(ctx, healthTimeout+time.Second)
	defer cancel()
	url := "http://127.0.0.1:" + strconv.Itoa(port) + "/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck: status %d", res.StatusCode)
	}
	return nil
}
