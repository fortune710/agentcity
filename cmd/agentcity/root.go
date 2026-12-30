package main

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// NewRootCmd constructs the agentcity Cobra root command with injectable writers.
func NewRootCmd(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "agentcity",
		Short:         "Turn any folder into a live Miniature Metropolis 3D city",
		Long:          "AgentCity scans folders containing .agentcity/city.json and renders them as a live 3D city on a local web server.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(stdout)
	root.SetErr(stderr)

	root.AddCommand(newVersionCmd(stdout))
	root.AddCommand(newStubCmd("init", "Initialize a city in a folder"))
	root.AddCommand(newStubCmd("scan", "Discover cities under configured roots", "list"))
	root.AddCommand(newStubCmd("up", "Start the local city server", "serve"))
	root.AddCommand(newStubCmd("watch", "Headless live file watcher"))
	root.AddCommand(newStubCmd("hook", "Forward agent hook payloads to the local server"))
	root.AddCommand(newStubCmd("test", "Run tests and ingest reports into state.json"))
	root.AddCommand(newStubCmd("replan", "Reclaim empty lots and repack districts"))
	root.AddCommand(newStubCmd("doctor", "Check environment health"))

	return root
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
