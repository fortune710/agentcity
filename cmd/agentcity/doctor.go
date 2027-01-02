package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/fortune710/agentcity/internal/citybuild"
	"github.com/fortune710/agentcity/internal/config"
	"github.com/fortune710/agentcity/internal/hooks"
	"github.com/fortune710/agentcity/internal/logging"
	"github.com/fortune710/agentcity/internal/scanner"
)

func newDoctorCmd(stdout io.Writer) *cobra.Command {
	var verbose bool
	var port int
	cmd := &cobra.Command{
		Use:   "doctor [path]",
		Short: "Check environment health",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(mustConfigPath())
			if err != nil {
				return err
			}
			if port == 0 {
				port = cfg.Port
			}
			root := ""
			if len(args) == 1 {
				root = args[0]
			}

			ok := true
			printCheck := func(level, name, detail string) {
				_, _ = fmt.Fprintf(stdout, "%s\t%s\t%s\n", level, name, detail)
				if level == "ERROR" {
					ok = false
				}
			}

			printCheck("ok", "config", fmt.Sprintf("port=%d host=%s", cfg.Port, cfg.Host))

			if _, err := exec.LookPath("git"); err != nil {
				printCheck("info", "git", "git not found on PATH (optional for non-git cities)")
			} else if verbose {
				out, _ := exec.Command("git", "version").Output()
				printCheck("ok", "git", strings.TrimSpace(string(out)))
			} else {
				printCheck("ok", "git", "available")
			}

			if runtime.GOOS == "linux" {
				data, err := os.ReadFile("/proc/sys/fs/inotify/max_user_watches") //nolint:gosec
				if err == nil {
					n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
					if n > 0 && n < 8192 {
						printCheck("warn", "inotify", fmt.Sprintf("max_user_watches=%d (low)", n))
					} else if verbose {
						printCheck("ok", "inotify", fmt.Sprintf("max_user_watches=%d", n))
					} else {
						printCheck("ok", "inotify", "ok")
					}
				}
			}

			ln, err := net.Listen("tcp", net.JoinHostPort(cfg.Host, strconv.Itoa(port)))
			if err != nil {
				printCheck("warn", "port", fmt.Sprintf("%d busy (up will fall back)", port))
			} else {
				_ = ln.Close()
				printCheck("ok", "port", fmt.Sprintf("%d available", port))
			}

			if root != "" {
				abs, err := filepath.Abs(root)
				if err != nil {
					return err
				}
				checkHookWiring(abs, printCheck)
				prev, err := citybuild.Load(abs)
				if err != nil {
					printCheck("ERROR", "city", err.Error())
				} else {
					files, err := scanner.Scan(abs)
					if err != nil {
						printCheck("ERROR", "scan", err.Error())
					} else {
						fileMetrics, _, err := citybuild.AnalyzeFiles(files)
						if err != nil {
							printCheck("ERROR", "metrics", err.Error())
						} else {
							res, err := citybuild.Reconcile(prev, files, fileMetrics)
							if err != nil {
								printCheck("ERROR", "reconcile", err.Error())
							} else if len(res) == 0 {
								printCheck("ok", "anti-inflation", "no findings")
							} else {
								for _, f := range res {
									printCheck("warn", string(f.Code), f.Message)
								}
							}
						}
					}
				}
			}

			health, err := logging.InspectLogFile("")
			if err != nil {
				printCheck("warn", "logs", err.Error())
			} else if !health.Exists {
				printCheck("info", "logs", "missing (no rotating log yet)")
			} else {
				detail := fmt.Sprintf("%s (%d bytes)", health.Path, health.SizeBytes)
				if len(health.LastErrors) > 0 {
					detail = fmt.Sprintf("%s; last_errors=%d", detail, len(health.LastErrors))
					printCheck("warn", "logs", detail)
					for _, line := range health.LastErrors {
						_, _ = fmt.Fprintf(stdout, "  %s\n", line)
					}
				} else {
					printCheck("ok", "logs", detail)
				}
			}

			if !ok {
				return fmt.Errorf("doctor found errors")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&verbose, "verbose", false, "Show detailed diagnostics")
	cmd.Flags().IntVar(&port, "port", 0, "Port to probe (default from config)")
	return cmd
}

func checkHookWiring(root string, printCheck func(level, name, detail string)) {
	wiring, err := hooks.CheckProjectHooks(root)
	if err != nil {
		printCheck("warn", "hooks", err.Error())
		return
	}
	if len(wiring) == 0 {
		printCheck("info", "hooks", "no supported coding agent detected")
		return
	}
	for _, w := range wiring {
		switch {
		case w.Err != nil:
			printCheck("warn", "hooks", fmt.Sprintf("%s: cannot check %s: %v", w.Agent, w.Path, w.Err))
		case !w.Wired:
			printCheck("warn", "hooks", fmt.Sprintf("%s: missing from %s (run agentcity init --hooks)", w.Agent, w.Path))
		default:
			printCheck("ok", "hooks", fmt.Sprintf("%s: wired in %s", w.Agent, w.Path))
			if w.Agent == hooks.AgentCodex {
				printCheck("warn", "hooks", "codex: trust project hooks with /hooks in Codex")
			}
		}
	}
}
