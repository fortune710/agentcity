package tests

import (
	"path"
	"strings"
)

// BuildingIndex maps slash-separated source paths to rename-stable building IDs.
type BuildingIndex map[string]string

// CoverageMap maps a test file to the source files it covers.
type CoverageMap map[string][]string

// BuildingUpdate is the aggregated result of tests that ran for one building.
type BuildingUpdate struct {
	Status  Status
	Failing []string
}

// StatusForUnmapped is the status used when no tests map to a file.
func StatusForUnmapped() Status { return StatusUnknown }

// MapTestFileToSource converts a test filename to its source file via naming conventions.
func MapTestFileToSource(testPath string) string {
	p := path.Clean(strings.ReplaceAll(testPath, "\\", "/"))
	if p == "." || p == "" {
		return ""
	}
	base, dir := path.Base(p), path.Dir(p)
	if dir == "." {
		dir = ""
	} else {
		dir += "/"
	}
	for _, ext := range []string{".ts", ".tsx", ".js", ".jsx"} {
		for _, mid := range []string{".test", ".spec"} {
			if strings.HasSuffix(base, mid+ext) {
				return dir + strings.TrimSuffix(base, mid+ext) + ext
			}
		}
	}
	switch {
	case strings.HasSuffix(base, "_test.go"):
		return dir + strings.TrimSuffix(base, "_test.go") + ".go"
	case strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py"):
		return dir + strings.TrimPrefix(base, "test_")
	case strings.HasSuffix(base, "_test.py"):
		return dir + strings.TrimSuffix(base, "_test.py") + ".py"
	}
	return ""
}

// MapReportToBuildings groups ran cases onto buildings. Unmapped and skip-only files are omitted.
func MapReportToBuildings(report *Report, index BuildingIndex, coverage CoverageMap) map[string]BuildingUpdate {
	out := map[string]BuildingUpdate{}
	if report == nil {
		return out
	}
	for _, c := range report.Cases {
		if c.Status == CaseSkip {
			continue
		}
		for _, src := range sourcesForCase(c, coverage) {
			id, ok := lookupBuilding(index, src)
			if !ok {
				continue
			}
			upd := out[id]
			if c.Status == CaseFail {
				upd.Status = StatusFail
				upd.Failing = append(upd.Failing, c.Name)
			} else if upd.Status != StatusFail {
				upd.Status = StatusPass
			}
			out[id] = upd
		}
	}
	return out
}

func sourcesForCase(c Case, coverage CoverageMap) []string {
	file := strings.ReplaceAll(c.File, "\\", "/")
	if coverage != nil {
		if mapped, ok := coverage[file]; ok {
			return mapped
		}
		for k, mapped := range coverage {
			if file == k || strings.HasSuffix(file, "/"+k) || path.Base(file) == k {
				return mapped
			}
		}
	}
	if src := MapTestFileToSource(file); src != "" {
		return []string{src}
	}
	return nil
}

func lookupBuilding(index BuildingIndex, source string) (string, bool) {
	source = strings.ReplaceAll(source, "\\", "/")
	if id, ok := index[source]; ok {
		return id, true
	}
	for p, id := range index {
		if strings.HasSuffix(source, "/"+p) || strings.HasSuffix(p, "/"+source) {
			return id, true
		}
	}
	return "", false
}
