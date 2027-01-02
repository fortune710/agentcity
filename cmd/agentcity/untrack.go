package main

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/fortune710/agentcity/internal/daemon"
)

func newUntrackCmd(stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "untrack [path|cityId]",
		Short: "Stop the daemon tracking a city, and keep it from being discovered again",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			target := "."
			if len(args) == 1 {
				target = args[0]
			}
			dir, err := daemon.DefaultDir()
			if err != nil {
				return err
			}
			removed, err := daemon.Open(dir).Untrack(target)
			if err != nil {
				return fmt.Errorf("untrack: %w", err)
			}
			for _, c := range removed {
				if _, err := fmt.Fprintf(stdout, "Stopped tracking %s\n", c.Path); err != nil {
					return err
				}
			}
			if len(removed) == 0 {
				_, err = fmt.Fprintf(stdout, "%s was not tracked; it will not be added by discovery\n", target)
			}
			return err
		},
	}
}
