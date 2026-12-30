package city

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"gopkg.in/yaml.v3"
)

var jsoncCommentRE = regexp.MustCompile(`(?m)^\s*//.*$|/\*[\s\S]*?\*/`)

// LoadAndMergeOverrides loads .agentcity/overrides.yaml and/or overrides.jsonc
// from cityRoot and merges them so file overrides always win over base.
func LoadAndMergeOverrides(cityRoot string, base Overrides) (Overrides, error) {
	out := cloneOverrides(base)
	agentDir := filepath.Join(cityRoot, ".agentcity")

	yamlPath := filepath.Clean(filepath.Join(agentDir, "overrides.yaml"))
	if data, err := os.ReadFile(yamlPath); err == nil { //nolint:gosec // explicit overrides path under city root
		var o Overrides
		if err := yaml.Unmarshal(data, &o); err != nil {
			return Overrides{}, fmt.Errorf("parse overrides.yaml: %w", err)
		}
		out = mergeOverrides(out, o)
	} else if !os.IsNotExist(err) {
		return Overrides{}, fmt.Errorf("read overrides.yaml: %w", err)
	}

	jsoncPath := filepath.Clean(filepath.Join(agentDir, "overrides.jsonc"))
	if data, err := os.ReadFile(jsoncPath); err == nil { //nolint:gosec // explicit overrides path under city root
		cleaned := jsoncCommentRE.ReplaceAll(data, nil)
		var o Overrides
		dec := json.NewDecoder(bytes.NewReader(cleaned))
		if err := dec.Decode(&o); err != nil {
			return Overrides{}, fmt.Errorf("parse overrides.jsonc: %w", err)
		}
		out = mergeOverrides(out, o)
	} else if !os.IsNotExist(err) {
		return Overrides{}, fmt.Errorf("read overrides.jsonc: %w", err)
	}

	return out, nil
}

func cloneOverrides(in Overrides) Overrides {
	out := Overrides{
		PinnedBuildings: append([]string(nil), in.PinnedBuildings...),
		HiddenFolders:   append([]string(nil), in.HiddenFolders...),
	}
	if in.Landmarks != nil {
		out.Landmarks = make(map[string]LandmarkOverride, len(in.Landmarks))
		for k, v := range in.Landmarks {
			out.Landmarks[k] = v
		}
	}
	if in.Districts != nil {
		out.Districts = make(map[string]DistrictOverride, len(in.Districts))
		for k, v := range in.Districts {
			out.Districts[k] = v
		}
	}
	return out
}

func mergeOverrides(base, over Overrides) Overrides {
	out := cloneOverrides(base)
	if len(over.PinnedBuildings) > 0 {
		out.PinnedBuildings = append([]string(nil), over.PinnedBuildings...)
	}
	if len(over.HiddenFolders) > 0 {
		out.HiddenFolders = append([]string(nil), over.HiddenFolders...)
	}
	if over.Landmarks != nil {
		if out.Landmarks == nil {
			out.Landmarks = map[string]LandmarkOverride{}
		}
		for k, v := range over.Landmarks {
			out.Landmarks[k] = v
		}
	}
	if over.Districts != nil {
		if out.Districts == nil {
			out.Districts = map[string]DistrictOverride{}
		}
		for k, v := range over.Districts {
			out.Districts[k] = v
		}
	}
	return out
}
