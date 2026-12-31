package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

func main() {
	cmd := NewRootCmd(os.Stdout, os.Stderr)
	err := cmd.Execute()
	if err != nil {
		logging.L().Error("cli.command_failed",
			zap.String("event", "cli.command_failed"),
			zap.Error(err),
		)
		fmt.Fprintln(os.Stderr, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	_ = logging.ShutdownDefault(ctx)
	cancel()
	if err != nil {
		os.Exit(1)
	}
}
