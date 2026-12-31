package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/layout"
)

func newReplanCmd(stdout io.Writer) *cobra.Command {
	var compact, dryRun, preservePinned bool
	cmd := &cobra.Command{
		Use:   "replan [path]",
		Short: "Reclaim empty lots and repack districts",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := "."
			if len(args) == 1 {
				root = args[0]
			}
			cityPath := filepath.Join(root, ".agentcity", "city.json")
			data, err := os.ReadFile(cityPath) //nolint:gosec
			if err != nil {
				return fmt.Errorf("read city.json: %w", err)
			}
			c, err := city.ParseCityJSON(data)
			if err != nil {
				return err
			}
			out, err := layout.Replan(c, layout.ReplanOptions{
				Compact:        compact,
				DryRun:         dryRun,
				PreservePinned: preservePinned,
			})
			if err != nil {
				return err
			}
			if dryRun {
				enc := json.NewEncoder(stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(out)
			}
			payload, err := json.MarshalIndent(out, "", "  ")
			if err != nil {
				return err
			}
			payload = append(payload, '\n')
			if err := os.WriteFile(cityPath, payload, 0o644); err != nil { //nolint:gosec
				return err
			}
			_, err = fmt.Fprintf(stdout, "Replanned %s (%d buildings)\n", cityPath, len(out.Buildings))
			return err
		},
	}
	cmd.Flags().BoolVar(&compact, "compact", true, "Reclaim empty lots")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Print result without writing")
	cmd.Flags().BoolVar(&preservePinned, "preserve-pinned", true, "Keep pinned building coordinates")
	return cmd
}
