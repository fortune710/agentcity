package city

import (
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/fortune710/agentcity/internal/metrics"
	"github.com/fortune710/agentcity/internal/scanner"
)

// FindingCode is a stable anti-inflation audit identifier.
type FindingCode string

const (
	// FindingFakeBuilding marks a city.json building whose path is not on disk.
	FindingFakeBuilding FindingCode = "FAKE_BUILDING"
	// FindingMissingFile marks a tracked/scanned file restored into a spare lot.
	FindingMissingFile FindingCode = "MISSING_FILE"
	// FindingFootprintClamped marks a footprint reduced to the metric-derived 1..6 cap.
	FindingFootprintClamped FindingCode = "FOOTPRINT_CLAMPED"
	// FindingIgnoredFileInjected marks an ignored, binary, or document path dropped from city.json.
	FindingIgnoredFileInjected FindingCode = "IGNORED_FILE_INJECTED"
	// FindingDuplicateFile marks an exact content duplicate or repeated building path.
	FindingDuplicateFile FindingCode = "DUPLICATE_FILE"
)

// Finding is one anti-inflation audit record.
type Finding struct {
	Code    FindingCode `json:"code"`
	Path    string      `json:"path,omitempty"`
	Message string      `json:"message"`
}

// ReconcileResult is the mutated city plus audit findings from Reconcile.
type ReconcileResult struct {
	City     *City     `json:"-"`
	Findings []Finding `json:"findings"`
	TotalLOC int       `json:"totalLoc"`
}

// Reconcile enforces anti-inflation rules against the scanned file set.
// Fake buildings are dropped, missing files are restored into spare lots,
// inflated footprints are clamped, ignored injections are removed, and
// exact duplicates are flagged and excluded from TotalLOC.
func Reconcile(c *City, scanned []scanner.File, fileMetrics map[string]metrics.FileMetrics) (*ReconcileResult, error) {
	if c == nil {
		return nil, fmt.Errorf("city is nil")
	}

	scannedByPath := make(map[string]scanner.File, len(scanned))
	for _, f := range scanned {
		rel := filepath.ToSlash(f.RelPath)
		if rel == "" {
			continue
		}
		f.RelPath = rel
		scannedByPath[rel] = f
	}
	root := inferScanRoot(scanned)

	result := &ReconcileResult{City: c}
	kept := make([]Building, 0, len(c.Buildings))
	seenPath := make(map[string]struct{}, len(c.Buildings))

	for _, b := range c.Buildings {
		if b.LotStatus == "empty" || b.Path == nil || strings.TrimSpace(*b.Path) == "" {
			clamped, changed := clampBuildingFootprint(b.Footprint, metrics.Footprint{}, false)
			if changed {
				result.Findings = append(result.Findings, Finding{
					Code:    FindingFootprintClamped,
					Message: "empty lot footprint clamped to 1..6",
				})
			}
			b.Footprint = clamped
			kept = append(kept, b)
			continue
		}

		rel := filepath.ToSlash(*b.Path)
		b.Path = strPtrCopy(rel)

		if _, dup := seenPath[rel]; dup {
			result.Findings = append(result.Findings, Finding{
				Code:    FindingDuplicateFile,
				Path:    rel,
				Message: "duplicate building path dropped",
			})
			continue
		}

		if _, ok := scannedByPath[rel]; !ok {
			if ignoredInjection(root, rel) {
				result.Findings = append(result.Findings, Finding{
					Code:    FindingIgnoredFileInjected,
					Path:    rel,
					Message: "ignored, binary, or document file dropped from city.json",
				})
				continue
			}
			result.Findings = append(result.Findings, Finding{
				Code:    FindingFakeBuilding,
				Path:    rel,
				Message: "building path is not on disk",
			})
			continue
		}

		maxFP, hasMetrics := metricFootprint(fileMetrics, rel)
		clamped, changed := clampBuildingFootprint(b.Footprint, maxFP, hasMetrics)
		if changed {
			result.Findings = append(result.Findings, Finding{
				Code:    FindingFootprintClamped,
				Path:    rel,
				Message: "footprint clamped to metric-derived max within 1..6",
			})
		}
		b.Footprint = clamped
		b.LotStatus = "occupied"
		seenPath[rel] = struct{}{}
		kept = append(kept, b)
	}

	missing := make([]string, 0)
	for rel := range scannedByPath {
		if _, ok := seenPath[rel]; !ok {
			missing = append(missing, rel)
		}
	}
	sort.Strings(missing)
	occ := NewOccupancy()
	for _, b := range kept {
		occ.Take(Area(b.Pos, b.Footprint))
	}
	for _, rel := range missing {
		fp := Footprint{W: 1, D: 1}
		if maxFP, ok := metricFootprint(fileMetrics, rel); ok {
			fp, _ = clampBuildingFootprint(Footprint{W: maxFP.W, D: maxFP.D}, maxFP, true)
		}
		b := restoreMissingBuilding(c, kept, occ, rel, fp)
		kept = append(kept, b)
		seenPath[rel] = struct{}{}
		result.Findings = append(result.Findings, Finding{
			Code:    FindingMissingFile,
			Path:    rel,
			Message: "tracked file restored into a spare lot",
		})
	}

	c.Buildings = kept
	result.TotalLOC = totalLOCExcludingDuplicates(kept, scannedByPath, fileMetrics, result)
	return result, nil
}

func restoreMissingBuilding(c *City, kept []Building, occ *Occupancy, rel string, fp Footprint) Building {
	dir := path.Dir(rel)
	di := districtIndexFor(c, dir)
	if di < 0 {
		x := nextDistrictX(c, kept)
		c.Districts = append(c.Districts, District{
			ID:     NewDistrictID(dir),
			Path:   dir,
			Bounds: Bounds{X: x, Z: 0, W: 24, D: 20},
			SpareLots: []Bounds{
				{X: x, Z: 0, W: 4, D: 4},
			},
		})
		di = len(c.Districts) - 1
	}
	pos := claimSpareLot(&c.Districts[di], occ, fp)
	return Building{
		ID:         NewBuildingID(rel),
		Path:       strPtrCopy(rel),
		DistrictID: c.Districts[di].ID,
		Pos:        pos,
		Footprint:  fp,
		LotStatus:  "occupied",
	}
}

// nextDistrictX is the first X to the right of every district and building.
func nextDistrictX(c *City, kept []Building) float64 {
	gap := math.Max(2.5, c.Grid.RoadWidth+1)
	x := 0.0
	for _, d := range c.Districts {
		x = math.Max(x, d.Bounds.X+d.Bounds.W+gap)
	}
	for _, b := range kept {
		x = math.Max(x, b.Pos.X+float64(b.Footprint.W)+gap)
	}
	return x
}

func districtIndexFor(c *City, dir string) int {
	for i, d := range c.Districts {
		if d.Path == dir || (dir == "." && (d.Path == "" || d.Path == ".")) {
			return i
		}
	}
	return -1
}

// claimSpareLot takes ground for fp that nothing stands on: a spare lot it fits
// in, else any spare lot, else the district's corner or next free grid spot.
func claimSpareLot(d *District, occ *Occupancy, fp Footprint) Pos {
	pos, ok := freeSpareLot(d.SpareLots, occ, fp)
	if !ok {
		pos = Pos{X: d.Bounds.X, Z: d.Bounds.Z}
		if !occ.Free(Area(pos, fp)) {
			pos = occ.Spot(d.Bounds, fp)
		}
	}
	area := Area(pos, fp)
	occ.Take(area)
	d.SpareLots = slices.DeleteFunc(d.SpareLots, func(lot Bounds) bool { return !occ.Free(lot) })
	d.Bounds.D = math.Max(d.Bounds.D, area.Z+area.D-d.Bounds.Z)
	return pos
}

func freeSpareLot(lots []Bounds, occ *Occupancy, fp Footprint) (Pos, bool) {
	var small *Pos
	for _, lot := range lots {
		pos := Pos{X: lot.X, Z: lot.Z}
		if !occ.Free(Area(pos, fp)) {
			continue
		}
		if int(lot.W) >= fp.W && int(lot.D) >= fp.D {
			return pos, true
		}
		if small == nil {
			small = &pos
		}
	}
	if small != nil {
		return *small, true
	}
	return Pos{}, false
}

func totalLOCExcludingDuplicates(
	buildings []Building,
	scannedByPath map[string]scanner.File,
	fileMetrics map[string]metrics.FileMetrics,
	result *ReconcileResult,
) int {
	type item struct {
		path string
		hash string
		loc  int
	}
	items := make([]item, 0, len(buildings))
	for _, b := range buildings {
		if b.Path == nil || b.LotStatus == "empty" {
			continue
		}
		rel := *b.Path
		hash := ""
		if f, ok := scannedByPath[rel]; ok {
			hash = f.Hash
		}
		loc := 0
		if m, ok := fileMetrics[rel]; ok {
			loc = m.LOC
			if hash == "" {
				hash = m.Hash
			}
		}
		items = append(items, item{path: rel, hash: hash, loc: loc})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].path < items[j].path })

	seenHash := make(map[string]string, len(items))
	total := 0
	for _, it := range items {
		if it.hash != "" {
			if first, ok := seenHash[it.hash]; ok {
				result.Findings = append(result.Findings, Finding{
					Code:    FindingDuplicateFile,
					Path:    it.path,
					Message: fmt.Sprintf("exact duplicate of %s excluded from total LOC", first),
				})
				continue
			}
			seenHash[it.hash] = it.path
		}
		total += it.loc
	}
	return total
}

func clampBuildingFootprint(fp Footprint, max metrics.Footprint, hasMetrics bool) (Footprint, bool) {
	capW, capD := 6, 6
	if hasMetrics {
		capW = clampInt(max.W, 1, 6)
		capD = clampInt(max.D, 1, 6)
	}
	out := Footprint{W: clampInt(fp.W, 1, capW), D: clampInt(fp.D, 1, capD)}
	return out, out != fp
}

func metricFootprint(fileMetrics map[string]metrics.FileMetrics, rel string) (metrics.Footprint, bool) {
	if fileMetrics == nil {
		return metrics.Footprint{}, false
	}
	m, ok := fileMetrics[rel]
	if !ok {
		return metrics.Footprint{}, false
	}
	return m.Footprint, true
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ignoredInjection(root, rel string) bool {
	if looksIgnoredPath(rel) {
		return true
	}
	if root == "" {
		return false
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	st, err := os.Stat(abs)
	if err != nil {
		return false
	}
	if st.IsDir() {
		return true
	}
	// Present on disk but absent from the scanned/tracked set: ignored, binary, or document.
	return true
}

func looksIgnoredPath(rel string) bool {
	slash := filepath.ToSlash(rel)
	if scanner.IsSkippedByExtension(slash) {
		return true
	}
	lower := strings.ToLower(slash)
	if strings.HasSuffix(lower, ".min.js") || strings.HasSuffix(lower, ".min.css") {
		return true
	}
	prefixes := []string{
		"node_modules/", "vendor/", "build/", "dist/", "out/",
		".git/", ".next/", ".cache/", ".turbo/", ".vercel/",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(slash, p) || strings.Contains(slash, "/"+p) {
			return true
		}
	}
	base := path.Base(slash)
	switch base {
	case "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "go.sum", "Cargo.lock", "poetry.lock":
		return true
	}
	parts := strings.Split(slash, "/")
	last := len(parts) - 1
	for i, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if !strings.HasPrefix(part, ".") {
			continue
		}
		// Hidden directories only — not the final file component.
		if i < last {
			return true
		}
	}
	return false
}

func inferScanRoot(scanned []scanner.File) string {
	for _, f := range scanned {
		if f.AbsPath == "" || f.RelPath == "" {
			continue
		}
		abs := filepath.Clean(f.AbsPath)
		rel := filepath.Clean(filepath.FromSlash(f.RelPath))
		sepRel := string(os.PathSeparator) + rel
		if strings.HasSuffix(abs, sepRel) {
			return filepath.Clean(strings.TrimSuffix(abs, rel))
		}
		if abs == rel {
			return "."
		}
	}
	return ""
}

func strPtrCopy(s string) *string {
	v := s
	return &v
}
