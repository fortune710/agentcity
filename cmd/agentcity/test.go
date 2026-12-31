package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/fortune710/agentcity/internal/cache"
	"github.com/fortune710/agentcity/internal/tests"
)

func newTestCmd(stdout io.Writer) *cobra.Command {
	var cityPath, reportDir string
	cmd := &cobra.Command{
		Use:   "test -- <cmd...>",
		Short: "Run tests and ingest reports into state.json",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			abs, err := filepath.Abs(cityPath)
			if err != nil {
				return err
			}
			if _, err := os.Stat(filepath.Join(abs, ".agentcity", "city.json")); err != nil {
				return fmt.Errorf("missing .agentcity/city.json in %s", abs)
			}
			if reportDir == "" {
				reportDir = filepath.Join(abs, ".agentcity", "reports")
			} else if !filepath.IsAbs(reportDir) {
				reportDir = filepath.Join(abs, reportDir)
			}
			if err := os.MkdirAll(reportDir, 0o750); err != nil {
				return err
			}
			injected := injectReporterFlags(args, reportDir)
			child := exec.Command(injected[0], injected[1:]...) // #nosec G204 -- user-requested test runner
			child.Dir, child.Stdout, child.Stderr, child.Stdin = abs, cmd.ErrOrStderr(), cmd.ErrOrStderr(), os.Stdin
			runErr := child.Run()
			st, transitions, ingestErr := tests.IngestReports(abs, reportDir, time.Now().UTC(), nil)
			if ingestErr != nil {
				if runErr != nil {
					return fmt.Errorf("test command failed: %w; ingest: %w", runErr, ingestErr)
				}
				return ingestErr
			}
			if err := persistRuntimeState(abs, st); err != nil {
				return err
			}
			if err := json.NewEncoder(stdout).Encode(map[string]any{"transitions": transitions}); err != nil {
				return err
			}
			return runErr
		},
	}
	cmd.Flags().StringVar(&cityPath, "path", ".", "City root containing .agentcity/city.json")
	cmd.Flags().StringVar(&reportDir, "report-dir", "", "Directory for injected test reports")
	return cmd
}

func persistRuntimeState(cityRoot string, st *tests.State) error {
	index, err := tests.LoadBuildingIndex(cityRoot)
	if err != nil || !cache.ShouldUse(len(index)) {
		return err
	}
	store, err := cache.Open(filepath.Join(cityRoot, ".agentcity", "cache.db"))
	if err != nil {
		return err
	}
	defer func() { _ = store.Close() }()
	return store.SaveState(st)
}

func injectReporterFlags(args []string, reportDir string) []string {
	if len(args) == 0 {
		return args
	}
	base := strings.ToLower(filepath.Base(args[0]))
	out := append([]string{}, args...)
	add := func(flag, value string) {
		for _, a := range out {
			if a == flag || strings.HasPrefix(a, flag+"=") {
				return
			}
		}
		if value == "" {
			out = append(out, flag)
			return
		}
		out = append(out, flag+"="+value)
	}
	switch {
	case strings.HasPrefix(base, "vitest"):
		add("--reporter", "json")
		add("--outputFile", filepath.Join(reportDir, "vitest.json"))
	case strings.HasPrefix(base, "jest"):
		add("--json", "")
		add("--outputFile", filepath.Join(reportDir, "jest.json"))
	case strings.HasPrefix(base, "pytest"):
		add("--junitxml", filepath.Join(reportDir, "pytest.xml"))
	case strings.HasPrefix(base, "gotestsum"):
		add("--junitfile", filepath.Join(reportDir, "gotestsum.xml"))
	case base == "go" && len(args) > 1 && args[1] == "test":
		if _, err := exec.LookPath("gotestsum"); err == nil {
			return append([]string{"gotestsum", "--junitfile=" + filepath.Join(reportDir, "gotestsum.xml"), "--"}, args...)
		}
	}
	return out
}
