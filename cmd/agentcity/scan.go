package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/config"
	"github.com/fortune710/agentcity/internal/gitutil"
)

type scanResult struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	CityID        string `json:"cityId,omitempty"`
	Git           bool   `json:"git"`
	BuildingCount int    `json:"buildingCount"`
}

func newScanCmd(stdout io.Writer) *cobra.Command {
	var roots []string
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "scan",
		Aliases: []string{"list"},
		Short:   "Discover cities under configured roots",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(mustConfigPath())
			if err != nil {
				return err
			}
			searchRoots := roots
			if len(searchRoots) == 0 {
				searchRoots = cfg.ScanRoots
			}
			if len(searchRoots) == 0 {
				home, err := os.UserHomeDir()
				if err != nil {
					return err
				}
				searchRoots = []string{home}
			}
			found, err := discoverCities(searchRoots, cfg.SkipPersonalRoots)
			if err != nil {
				return err
			}
			if asJSON {
				enc := json.NewEncoder(stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(found)
			}
			if len(found) == 0 {
				_, err = fmt.Fprintln(stdout, "No cities found.")
				return err
			}
			for _, c := range found {
				git := "non-git"
				if c.Git {
					git = "git"
				}
				_, err = fmt.Fprintf(stdout, "%s\t%s\t%s\t%d buildings\n", c.Name, c.Path, git, c.BuildingCount)
				if err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&roots, "roots", nil, "Root directories to scan for .agentcity/city.json")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Emit JSON")
	return cmd
}

func mustConfigPath() string {
	p, err := config.DefaultPath()
	if err != nil {
		return ""
	}
	return p
}

func discoverCities(roots, skipPersonal []string) ([]scanResult, error) {
	home, _ := os.UserHomeDir()
	skip := map[string]struct{}{}
	for _, name := range skipPersonal {
		if home != "" {
			skip[filepath.Clean(filepath.Join(home, name))] = struct{}{}
		}
	}

	seen := map[string]struct{}{}
	var out []scanResult
	for _, root := range roots {
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, err
		}
		err = filepath.WalkDir(abs, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if !d.IsDir() {
				return nil
			}
			base := filepath.Base(path)
			if base == ".git" || base == "node_modules" || base == "vendor" || base == "dist" {
				return filepath.SkipDir
			}
			if shouldSkipPersonal(path, skip, abs) {
				return filepath.SkipDir
			}
			cityPath := filepath.Join(path, ".agentcity", "city.json")
			if _, err := os.Stat(cityPath); err != nil {
				return nil
			}
			clean := filepath.Clean(path)
			if _, ok := seen[clean]; ok {
				return filepath.SkipDir
			}
			seen[clean] = struct{}{}
			data, err := os.ReadFile(cityPath) //nolint:gosec
			if err != nil {
				return nil
			}
			c, err := city.ParseCityJSON(data)
			if err != nil {
				return nil
			}
			out = append(out, scanResult{
				Name:          c.Name,
				Path:          clean,
				CityID:        c.CityID,
				Git:           gitutil.IsRepo(clean),
				BuildingCount: len(c.Buildings),
			})
			return filepath.SkipDir
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func shouldSkipPersonal(path string, skip map[string]struct{}, searchRoot string) bool {
	clean := filepath.Clean(path)
	for personal := range skip {
		if clean == personal {
			// Allow explicit targeting of the personal folder itself.
			if filepath.Clean(searchRoot) == personal || strings.HasPrefix(filepath.Clean(searchRoot)+string(os.PathSeparator), personal+string(os.PathSeparator)) {
				return false
			}
			return true
		}
		if strings.HasPrefix(clean, personal+string(os.PathSeparator)) {
			return !strings.HasPrefix(filepath.Clean(searchRoot), personal)
		}
	}
	return false
}
