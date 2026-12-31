package logging

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"

	"go.opentelemetry.io/contrib/bridges/otelzap"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.uber.org/zap/zapcore"
)

const (
	defaultPostHogHost = "https://us.i.posthog.com"
	postHogLogsPath    = "/i/v1/logs"
	serviceName        = "agentcity-cli"
)

// Set via GoReleaser ldflags from POSTHOG_PROJECT_TOKEN. Never a phx_ personal key.
var embeddedPostHogToken string

// ResolvePostHogConfig returns the project token and host.
// Precedence: explicit args, AGENTCITY_POSTHOG_* env, embedded ldflag, default host.
func ResolvePostHogConfig(token, host string) (string, string) {
	if token == "" {
		token = os.Getenv("AGENTCITY_POSTHOG_TOKEN")
	}
	if token == "" {
		token = embeddedPostHogToken
	}
	if host == "" {
		host = os.Getenv("AGENTCITY_POSTHOG_HOST")
	}
	if host == "" {
		host = defaultPostHogHost
	}
	return token, host
}

func validateProjectToken(token string) error {
	if token == "" {
		return nil
	}
	if strings.HasPrefix(token, "phx_") {
		return fmt.Errorf("AGENTCITY_POSTHOG_TOKEN must be a phc_ project token, not a personal key")
	}
	if !strings.HasPrefix(token, "phc_") {
		return fmt.Errorf("AGENTCITY_POSTHOG_TOKEN must start with phc_")
	}
	return nil
}

func startOTLP(ctx context.Context, token, host string) (zapcore.Core, func(context.Context) error, error) {
	u, err := url.Parse(host)
	if err != nil {
		return nil, nil, fmt.Errorf("parse posthog host: %w", err)
	}
	endpoint := u.Host
	if endpoint == "" {
		endpoint = strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
	}
	opts := []otlploghttp.Option{
		otlploghttp.WithEndpoint(endpoint),
		otlploghttp.WithURLPath(postHogLogsPath),
		otlploghttp.WithHeaders(map[string]string{"Authorization": "Bearer " + token}),
	}
	if u.Scheme != "https" {
		opts = append(opts, otlploghttp.WithInsecure())
	}
	exp, err := otlploghttp.New(ctx, opts...)
	if err != nil {
		return nil, nil, fmt.Errorf("otlp exporter: %w", err)
	}
	res, err := resource.New(ctx, resource.WithAttributes(attribute.String("service.name", serviceName)))
	if err != nil {
		_ = exp.Shutdown(ctx)
		return nil, nil, fmt.Errorf("otlp resource: %w", err)
	}
	provider := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(exp)),
		sdklog.WithResource(res),
	)
	core := otelzap.NewCore(serviceName, otelzap.WithLoggerProvider(provider))
	shutdown := func(c context.Context) error {
		return provider.Shutdown(c)
	}
	return core, shutdown, nil
}
