package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/citybuild"
	"github.com/fortune710/agentcity/internal/daemon"
	"github.com/fortune710/agentcity/internal/hooks"
)

func newInitCmd(stdout io.Writer) *cobra.Command {
	var name string
	var force bool
	var installHooks bool
	cmd := &cobra.Command{
		Use:   "init [path]",
		Short: "Initialize a city in a folder",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			if installHooks {
				if err := hooks.ValidateProjectHooks(path); err != nil {
					return fmt.Errorf("validate hooks: %w", err)
				}
			}
			if installHooks && !force {
				existing, err := citybuild.Load(path)
				if err == nil {
					if cmd.Flags().Changed("name") && name != existing.Name {
						return fmt.Errorf("city already exists with name %q (use --force to replace it)", existing.Name)
					}
					installed, err := hooks.InstallProjectHooks(path)
					if err != nil {
						return fmt.Errorf("install hooks: %w", err)
					}
					if _, err := fmt.Fprintf(stdout, "Hooks ready for city %q in %s\n", existing.Name, path); err != nil {
						return err
					}
					if err := printHookSummary(stdout, installed); err != nil {
						return err
					}
					return track(cmd.Context(), stdout, path, existing.CityID)
				}
				if !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			c, err := city.Init(path, city.Options{Name: name, Force: force})
			if err != nil {
				return err
			}
			var installed []hooks.Installed
			if installHooks {
				if installed, err = hooks.InstallProjectHooks(path); err != nil {
					return fmt.Errorf("install hooks: %w", err)
				}
			}
			if _, err := fmt.Fprintf(stdout, "Initialized city %q in %s/.agentcity/city.json\n", c.Name, path); err != nil {
				return err
			}
			if installHooks {
				if err := printHookSummary(stdout, installed); err != nil {
					return err
				}
			}
			return track(cmd.Context(), stdout, path, c.CityID)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "City display name (defaults to folder basename)")
	cmd.Flags().BoolVar(&installHooks, "hooks", false, "Install hooks for detected agents")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite an existing city.json")
	return cmd
}

// track hands a new city to the background daemon.
func track(ctx context.Context, stdout io.Writer, path, cityID string) error {
	registerCity(ctx, path, cityID, daemon.SourceInit)
	return setUpDaemonOnce(ctx, stdout)
}

func printHookSummary(out io.Writer, installed []hooks.Installed) error {
	var table strings.Builder
	w := tabwriter.NewWriter(&table, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "\nAGENT\tSTATUS\tFILE")
	native, codex := false, false
	for _, item := range installed {
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\n", item.Agent, item.Status, item.Path)
		native = native || item.Agent != hooks.AgentPortable
		codex = codex || item.Agent == hooks.AgentCodex
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("format hook summary: %w", err)
	}
	if !native {
		table.WriteString("\nNo Claude Code, Codex, Antigravity or Cursor install found.\n")
	}
	if codex {
		table.WriteString("\nCodex skips new project hooks until you trust them: open Codex here and run /hooks.\n")
	}
	table.WriteString("\nCopilot, Kiro and other Agent Plugins clients: add the plugin in .agentcity/agent-plugin.\n")
	_, err := io.WriteString(out, table.String())
	return err
}
