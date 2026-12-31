package tests

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// LoadBuildingIndex reads rename-stable IDs from .agentcity/city.json.
func LoadBuildingIndex(cityRoot string) (BuildingIndex, error) {
	// #nosec G304 -- cityRoot is an explicit city directory chosen by the CLI caller
	data, err := os.ReadFile(filepath.Join(cityRoot, ".agentcity", "city.json"))
	if err != nil {
		return nil, fmt.Errorf("read city.json: %w", err)
	}
	var doc struct {
		Buildings []struct {
			ID   string  `json:"id"`
			Path *string `json:"path"`
		} `json:"buildings"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse city.json: %w", err)
	}
	idx := BuildingIndex{}
	for _, b := range doc.Buildings {
		if b.Path != nil && *b.Path != "" {
			idx[filepath.ToSlash(*b.Path)] = b.ID
		}
	}
	return idx, nil
}

// IngestReports parses reports in reportDir, merges them into state.json, and returns transitions.
func IngestReports(cityRoot, reportDir string, runAt time.Time, coverage CoverageMap) (*State, []Transition, error) {
	index, err := LoadBuildingIndex(cityRoot)
	if err != nil {
		return nil, nil, err
	}
	st, err := LoadState(cityRoot)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(reportDir)
	if err != nil {
		return nil, nil, fmt.Errorf("read reports: %w", err)
	}
	var transitions []Transition
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		report, err := parseReportFile(filepath.Join(reportDir, entry.Name()))
		if err != nil {
			return nil, nil, err
		}
		if report == nil {
			continue
		}
		transitions = append(transitions, st.Merge(MapReportToBuildings(report, index, coverage), runAt, report.Source)...)
	}
	if err := SaveState(cityRoot, st); err != nil {
		return nil, nil, err
	}
	logging.L().Info("tests.report_ingested",
		zap.String("event", "tests.report_ingested"),
		zap.Int("transitions", len(transitions)),
	)
	return st, transitions, nil
}

func parseReportFile(path string) (*Report, error) {
	lower := strings.ToLower(path)
	// #nosec G304 -- path comes from os.ReadDir over the caller-provided reports directory
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	switch {
	case strings.HasSuffix(lower, ".xml"):
		return JUnitParser().Parse(data)
	case strings.HasSuffix(lower, ".json") && strings.Contains(lower, "jest"):
		return JestParser().Parse(data)
	case strings.HasSuffix(lower, ".json"):
		return VitestParser().Parse(data)
	default:
		return nil, nil
	}
}
