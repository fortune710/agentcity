package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

type startTimeKey struct{}

// NewRootCmd constructs the agentcity Cobra root command with injectable writers.
func NewRootCmd(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "agentcity",
		Short:         "Turn any folder into a live Miniature Metropolis 3D city",
		Long:          "AgentCity scans folders containing .agentcity/city.json and renders them as a live 3D city on a local web server.",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if !logging.HasDefault() {
				_, err := logging.Init(logging.Options{
					Level:         os.Getenv("AGENTCITY_LOG_LEVEL"),
					CLIVersion:    version,
					ShipToPostHog: os.Getenv("AGENTCITY_TELEMETRY") == "on",
				})
				if err != nil {
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "logging init failed: %v\n", err)
					logging.SetDefault(zap.NewNop())
				}
			}
			ctx := logging.IntoContext(cmd.Context(), logging.L())
			ctx = contextWithStart(ctx, time.Now())
			cmd.SetContext(ctx)
			logging.L().Info("cli.command_started",
				zap.String("event", "cli.command_started"),
				zap.String("command", cmd.Name()),
			)
			return nil
		},
		PersistentPostRun: func(cmd *cobra.Command, args []string) {
			start, _ := cmd.Context().Value(startTimeKey{}).(time.Time)
			logging.L().Info("cli.command_completed",
				zap.String("event", "cli.command_completed"),
				zap.String("command", cmd.Name()),
				zap.Int64("duration_ms", time.Since(start).Milliseconds()),
			)
			_ = logging.L().Sync()
		},
	}
	root.SetOut(stdout)
	root.SetErr(stderr)

	root.AddCommand(newVersionCmd(stdout))
	root.AddCommand(newInitCmd(stdout))
	root.AddCommand(newScanCmd(stdout))
	root.AddCommand(newUpCmd(stdout))
	root.AddCommand(newWatchCmd(stdout))
	root.AddCommand(newStubCmd("hook", "Forward agent hook payloads to the local server"))
	root.AddCommand(newTestCmd(stdout))
	root.AddCommand(newReplanCmd(stdout))
	root.AddCommand(newDoctorCmd(stdout))

	return root
}

func contextWithStart(ctx context.Context, start time.Time) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, startTimeKey{}, start)
}

func newStubCmd(name, short string, aliases ...string) *cobra.Command {
	return &cobra.Command{
		Use:     name,
		Short:   short,
		Aliases: aliases,
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("%s is not implemented yet (coming in a later Phase 1 PR)", name)
		},
	}
}
