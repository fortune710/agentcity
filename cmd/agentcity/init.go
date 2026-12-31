package main

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/fortune710/agentcity/internal/city"
)

func newInitCmd(stdout io.Writer) *cobra.Command {
	var name string
	var force bool
	cmd := &cobra.Command{
		Use:   "init [path]",
		Short: "Initialize a city in a folder",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			c, err := city.Init(path, city.Options{Name: name, Force: force})
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(stdout, "Initialized city %q in %s/.agentcity/city.json\n", c.Name, path)
			return err
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "City display name (defaults to folder basename)")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite an existing city.json")
	return cmd
}
