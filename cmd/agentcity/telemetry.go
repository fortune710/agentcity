package main

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/config"
	"github.com/fortune710/agentcity/internal/logging"
)

func newTelemetryCmd(stdout io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "telemetry",
		Short: "Manage opt-in CLI telemetry consent",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "on",
		Short: "Enable telemetry shipping",
		RunE: func(cmd *cobra.Command, args []string) error {
			return setTelemetry(stdout, true)
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "off",
		Short: "Disable telemetry shipping",
		RunE: func(cmd *cobra.Command, args []string) error {
			return setTelemetry(stdout, false)
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "status",
		Short: "Show telemetry consent status",
		RunE: func(cmd *cobra.Command, args []string) error {
			return printTelemetryStatus(cmd, stdout)
		},
	})
	return cmd
}

func setTelemetry(stdout io.Writer, enabled bool) error {
	path, err := config.DefaultPath()
	if err != nil {
		return err
	}
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	if err := config.EnsureInstallID(&cfg); err != nil {
		return err
	}
	cfg.Telemetry.Enabled = enabled
	cfg.Telemetry.Prompted = true
	if err := config.Save(path, cfg); err != nil {
		return err
	}
	logging.L().Info("telemetry.consent_updated",
		zap.String("event", "telemetry.consent_updated"),
		zap.String("source", "cli_command"),
		zap.Bool("enabled", enabled),
		zap.String("user_id", cfg.Telemetry.InstallID),
	)
	state := "off"
	if enabled {
		state = "on"
	}
	_, err = fmt.Fprintf(stdout, "telemetry: %s\n", state)
	return err
}

func printTelemetryStatus(cmd *cobra.Command, stdout io.Writer) error {
	path, err := config.DefaultPath()
	if err != nil {
		return err
	}
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	tty := stdinIsTTY()
	if consentTTY != nil {
		tty = *consentTTY
	}
	ci := config.DetectCI()
	if consentCI != nil {
		ci = *consentCI
	}
	enabled := config.ResolveEnabled(cfg, config.ResolveOpts{
		Env:  config.TelemetryEnv(),
		Flag: telemetryFlag,
		TTY:  tty,
		CI:   ci,
	})
	state := "off"
	if enabled {
		state = "on"
	}
	if _, err := fmt.Fprintf(stdout, "telemetry: %s\n", state); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "prompted: %t\n", cfg.Telemetry.Prompted); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "install_id: %s\n", cfg.Telemetry.InstallID); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "host: %s\n", cfg.Telemetry.Host)
	return err
}

func newHookCmd() *cobra.Command {
	return &cobra.Command{
		Use:           "hook",
		Short:         "Forward agent hook payloads to the local server",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return nil
		},
	}
}
