package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/fortune710/agentcity/internal/watcher"
)

func newWatchCmd(stdout io.Writer) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "watch [path]",
		Short: "Headless live file watcher",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := "."
			if len(args) == 1 {
				root = args[0]
			}
			abs, err := filepath.Abs(root)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			w, err := watcher.New(watcher.Options{Root: abs, Debounce: 100 * time.Millisecond})
			if err != nil {
				return err
			}
			defer func() { _ = w.Close() }()
			if err := w.Start(ctx); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(stdout, "watching %s\n", abs)
			for {
				select {
				case <-ctx.Done():
					return nil
				case ev, ok := <-w.Events():
					if !ok {
						return nil
					}
					if asJSON {
						_ = json.NewEncoder(stdout).Encode(map[string]string{
							"op":   ev.Op.String(),
							"path": ev.Path,
							"from": ev.From(),
							"to":   ev.To(),
						})
					} else {
						_, _ = fmt.Fprintf(stdout, "%s %s\n", ev.Op.String(), ev.Path)
					}
				}
			}
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Emit JSON events")
	return cmd
}
