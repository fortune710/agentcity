package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

const (
	hookDefaultPort = 4747
	hookTimeout     = 200 * time.Millisecond
)

var hookHTTPClient = &http.Client{
	Timeout: hookTimeout,
	Transport: &http.Transport{
		Proxy:                 nil,
		DisableKeepAlives:     true,
		ResponseHeaderTimeout: hookTimeout,
		ExpectContinueTimeout: 0,
	},
}

func newHookCmd() *cobra.Command {
	var port int
	cmd := &cobra.Command{
		Use:   "hook [agent]",
		Short: "Forward agent hook payloads to the local server",
		Long:  "Reads JSON from stdin and POSTs it to http://127.0.0.1:<port>/hooks/{agent}. Always exits 0 so host coding agents are never blocked.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			agent := "portable"
			if len(args) == 1 && strings.TrimSpace(args[0]) != "" {
				agent = strings.ToLower(strings.TrimSpace(args[0]))
			}
			body, err := io.ReadAll(cmd.InOrStdin())
			if err != nil {
				logging.L().Warn("hook.dispatched_cli",
					zap.String("event", "hook.dispatched_cli"),
					zap.String("agent", agent),
					zap.String("status", "stdin_error"),
				)
				return nil
			}
			dispatchHookCLI(agent, port, body)
			return nil
		},
	}
	cmd.Flags().IntVar(&port, "port", hookDefaultPort, "Local agentcity up port")
	return cmd
}

func dispatchHookCLI(agent string, port int, body []byte) {
	start := time.Now()
	if port <= 0 {
		port = hookDefaultPort
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/hooks/%s", port, agent)
	ctx, cancel := context.WithTimeout(context.Background(), hookTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		logging.L().Warn("hook.dispatched_cli",
			zap.String("event", "hook.dispatched_cli"),
			zap.String("agent", agent),
			zap.String("status", "request_error"),
			zap.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := hookHTTPClient.Do(req)
	status := "ok"
	code := 0
	if err != nil {
		status = "offline"
	} else {
		code = res.StatusCode
		_ = res.Body.Close()
		if code >= 400 {
			status = "rejected"
		}
	}
	logging.L().Info("hook.dispatched_cli",
		zap.String("event", "hook.dispatched_cli"),
		zap.String("agent", agent),
		zap.String("status", status),
		zap.Int("http_status", code),
		zap.Int("port", port),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
}
