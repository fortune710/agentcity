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

func postHogLogsURL(host string) (string, error) {
	host = strings.TrimRight(strings.TrimSpace(host), "/")
	if host == "" {
		host = defaultPostHogHost
	}
	u, err := url.Parse(host)
	if err != nil {
		return "", fmt.Errorf("parse posthog host: %w", err)
	}
	if u.Scheme == "" {
		host = "https://" + strings.TrimPrefix(host, "//")
		u, err = url.Parse(host)
		if err != nil {
			return "", fmt.Errorf("parse posthog host: %w", err)
		}
	}
	if u.Host == "" {
		return "", fmt.Errorf("parse posthog host: missing host")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !isLoopbackHost(u.Hostname()) {
			return "", fmt.Errorf("AGENTCITY_POSTHOG_HOST must use https")
		}
	default:
		return "", fmt.Errorf("AGENTCITY_POSTHOG_HOST must use https")
	}
	return strings.TrimRight(host, "/") + postHogLogsPath, nil
}

func isLoopbackHost(host string) bool {
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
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

func startOTLP(ctx context.Context, token, host, service string) (zapcore.Core, func(context.Context) error, error) {
	if service == "" {
		service = serviceName
	}
	endpointURL, err := postHogLogsURL(host)
	if err != nil {
		return nil, nil, err
	}
	opts := []otlploghttp.Option{
		otlploghttp.WithEndpointURL(endpointURL),
		otlploghttp.WithHeaders(map[string]string{"Authorization": "Bearer " + token}),
	}
	exp, err := otlploghttp.New(ctx, opts...)
	if err != nil {
		return nil, nil, fmt.Errorf("otlp exporter: %w", err)
	}
	res, err := resource.New(ctx, resource.WithAttributes(attribute.String("service.name", service)))
	if err != nil {
		_ = exp.Shutdown(ctx)
		return nil, nil, fmt.Errorf("otlp resource: %w", err)
	}
	provider := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(exp)),
		sdklog.WithResource(res),
	)
	core := otelzap.NewCore(service, otelzap.WithLoggerProvider(provider))
	shutdown := func(c context.Context) error {
		return provider.Shutdown(c)
	}
	return core, shutdown, nil
}
