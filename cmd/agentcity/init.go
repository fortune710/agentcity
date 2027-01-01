package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/fortune710/agentcity/internal/city"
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
				existing, err := loadCity(path)
				if err == nil {
					if cmd.Flags().Changed("name") && name != existing.Name {
						return fmt.Errorf("city already exists with name %q (use --force to replace it)", existing.Name)
					}
					if err := hooks.InstallProjectHooks(path); err != nil {
						return fmt.Errorf("install hooks: %w", err)
					}
					_, err = fmt.Fprintf(stdout, "Installed hooks for city %q in %s\n", existing.Name, path)
					return err
				}
				if !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			c, err := city.Init(path, city.Options{Name: name, Force: force})
			if err != nil {
				return err
			}
			if installHooks {
				if err := hooks.InstallProjectHooks(path); err != nil {
					return fmt.Errorf("install hooks: %w", err)
				}
			}
			_, err = fmt.Fprintf(stdout, "Initialized city %q in %s/.agentcity/city.json\n", c.Name, path)
			return err
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "City display name (defaults to folder basename)")
	cmd.Flags().BoolVar(&installHooks, "hooks", false, "Install hooks for detected agents")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite an existing city.json")
	return cmd
}
