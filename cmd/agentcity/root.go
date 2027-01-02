package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

type startTimeKey struct{}

var (
	telemetryFlag string
	logInst       *logging.Instance
	ownedLogger   bool
)

// NewRootCmd constructs the agentcity Cobra root command with injectable writers.
func NewRootCmd(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "agentcity",
		Short:         "Turn any folder into a live Miniature Metropolis 3D city",
		Long:          "AgentCity scans folders containing .agentcity/city.json and renders them as a live 3D city on a local web server.",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			state, err := prepareConsent(cmd)
			if err != nil {
				return err
			}
			if !logging.HasDefault() {
				inst, initErr := logging.Init(logging.Options{
					Level:         os.Getenv("AGENTCITY_LOG_LEVEL"),
					CLIVersion:    version,
					UserID:        state.cfg.Telemetry.InstallID,
					ShipToPostHog: state.enabled,
					PostHogHost:   state.cfg.Telemetry.Host,
					ShipWhile:     stillConsented(runningFlag(), state.tty, state.ci),
				})
				if initErr != nil {
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "logging init failed: %v\n", initErr)
					logging.SetDefault(zap.NewNop())
				} else {
					logInst = inst
					ownedLogger = true
				}
			}
			logConsent(state)
			ctx := logging.IntoContext(cmd.Context(), logging.L())
			ctx = contextWithStart(ctx, time.Now())
			cmd.SetContext(ctx)
			if cmd.Name() != "hook" {
				logging.L().Info("cli.command_started",
					zap.String("event", "cli.command_started"),
					zap.String("command", commandName(cmd)),
				)
			}
			return nil
		},
		PersistentPostRun: func(cmd *cobra.Command, args []string) {
			if cmd.Name() != "hook" {
				start, _ := cmd.Context().Value(startTimeKey{}).(time.Time)
				logging.L().Info("cli.command_completed",
					zap.String("event", "cli.command_completed"),
					zap.String("command", commandName(cmd)),
					zap.Int64("duration_ms", time.Since(start).Milliseconds()),
				)
			}
			_ = logging.L().Sync()
			if ownedLogger && logInst != nil {
				_ = logInst.Shutdown(context.Background())
				logInst = nil
				ownedLogger = false
				logging.ResetDefault()
			}
		},
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.PersistentFlags().StringVar(&telemetryFlag, "telemetry", "", "Override telemetry consent for this run: on|off")

	root.AddCommand(newVersionCmd(stdout))
	root.AddCommand(newInitCmd(stdout))
	root.AddCommand(newScanCmd(stdout))
	root.AddCommand(newUpCmd(stdout))
	root.AddCommand(newWatchCmd(stdout))
	root.AddCommand(newHookCmd())
	root.AddCommand(newTestCmd(stdout))
	root.AddCommand(newReplanCmd(stdout))
	root.AddCommand(newDoctorCmd(stdout))
	root.AddCommand(newTelemetryCmd(stdout))
	root.AddCommand(newDaemonCmd(stdout))
	root.AddCommand(newUntrackCmd(stdout))
	root.AddCommand(newLoginCmd(stdout))
	root.AddCommand(newLogoutCmd(stdout))
	root.AddCommand(newSyncCmd(stdout))
	root.AddCommand(newMembersCmd(stdout))

	return root
}

// commandName is the command as typed, such as "daemon status".
func commandName(cmd *cobra.Command) string {
	return strings.TrimPrefix(cmd.CommandPath(), "agentcity ")
}

func contextWithStart(ctx context.Context, start time.Time) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, startTimeKey{}, start)
}
