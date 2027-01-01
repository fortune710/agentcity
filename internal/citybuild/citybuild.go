// Package citybuild turns a project folder into its city and live snapshot.
package citybuild

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/layout"
	"github.com/fortune710/agentcity/internal/metrics"
	"github.com/fortune710/agentcity/internal/pathutil"
	"github.com/fortune710/agentcity/internal/protocol"
	"github.com/fortune710/agentcity/internal/scanner"
)

// Load reads the city stored in root.
func Load(root string) (*city.City, error) {
	path := filepath.Join(root, ".agentcity", "city.json")
	data, err := pathutil.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read city.json: %w", err)
	}
	return city.ParseCityJSON(data)
}

// Write stores c in root. It replaces city.json in one step, because the CLI
// and the daemon can read it while it is being written.
func Write(root string, c *city.City) error {
	path := filepath.Join(root, ".agentcity", "city.json")
	payload, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	// Leaving an unchanged file alone keeps it out of the user's diffs and editors.
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, payload) { //nolint:gosec
		return nil
	}
	return pathutil.WriteFileAtomic(path, payload, 0o644)
}

// AnalyzeFiles measures each file.
func AnalyzeFiles(files []scanner.File) (map[string]metrics.FileMetrics, []layout.FileSpec, error) {
	out := make(map[string]metrics.FileMetrics, len(files))
	specs := make([]layout.FileSpec, 0, len(files))
	for _, f := range files {
		src, err := os.ReadFile(f.AbsPath) //nolint:gosec
		if err != nil {
			return nil, nil, err
		}
		loc := metrics.CountLOC(f.RelPath, src)
		lang := metrics.DetectLanguage(f.RelPath)
		tier := metrics.ResolveTier(loc, "")
		fp := metrics.FootprintFromFuncs(metrics.EstimateFuncCount(src))
		m := metrics.FileMetrics{LOC: loc, Language: lang, Tier: tier, Footprint: fp, Hash: f.Hash}
		rel := filepath.ToSlash(f.RelPath)
		out[rel] = m
		specs = append(specs, layout.FileSpec{Path: rel, Hash: f.Hash, Footprint: fp})
	}
	return out, specs, nil
}

// Rebuild rescans root and lays the city out again, keeping existing lots.
func Rebuild(root string, prev *city.City) (*city.City, []city.Finding, map[string]metrics.FileMetrics, error) {
	files, err := scanner.Scan(root)
	if err != nil {
		return nil, nil, nil, err
	}
	fileMetrics, specs, err := AnalyzeFiles(files)
	if err != nil {
		return nil, nil, nil, err
	}
	packed, err := layout.Pack(prev, specs, layout.PackOptions{MemoryKey: root})
	if err != nil {
		return nil, nil, nil, err
	}
	if prev != nil {
		packed.Name = prev.Name
		packed.CityID = prev.CityID
		packed.Overrides = prev.Overrides
	}
	res, err := city.Reconcile(packed, files, fileMetrics)
	if err != nil {
		return nil, nil, nil, err
	}
	return res.City, res.Findings, fileMetrics, nil
}

// Reconcile reports where c disagrees with the files.
func Reconcile(c *city.City, files []scanner.File, fileMetrics map[string]metrics.FileMetrics) ([]city.Finding, error) {
	res, err := city.Reconcile(c, files, fileMetrics)
	if err != nil {
		return nil, err
	}
	return res.Findings, nil
}

// Snapshot is what the browser renders.
func Snapshot(c *city.City, fileMetrics map[string]metrics.FileMetrics) protocol.CitySnapshot {
	buildings := make([]protocol.SnapshotBuilding, 0, len(c.Buildings))
	for _, b := range c.Buildings {
		pos := protocol.SnapshotPos{X: b.Pos.X, Z: b.Pos.Z}
		footprint := protocol.SnapshotFootprint{W: b.Footprint.W, D: b.Footprint.D}
		sb := protocol.SnapshotBuilding{
			ID:         b.ID,
			DistrictID: b.DistrictID,
			LotStatus:  b.LotStatus,
			Language:   "text",
			Tier:       "house",
			Pos:        &pos,
			Footprint:  &footprint,
		}
		if b.Path != nil {
			sb.Path = *b.Path
			if m, ok := fileMetrics[*b.Path]; ok {
				sb.Language = m.Language
				sb.Tier = string(m.Tier)
				sb.Loc = m.LOC
			}
		}
		buildings = append(buildings, sb)
	}
	districts := make([]protocol.SnapshotDistrict, 0, len(c.Districts))
	for _, d := range c.Districts {
		sd := protocol.SnapshotDistrict{
			ID:   d.ID,
			Path: d.Path,
			Bounds: protocol.SnapshotBounds{
				X: d.Bounds.X,
				Z: d.Bounds.Z,
				W: d.Bounds.W,
				D: d.Bounds.D,
			},
		}
		for _, lot := range d.SpareLots {
			sd.SpareLots = append(sd.SpareLots, protocol.SnapshotBounds{
				X: lot.X, Z: lot.Z, W: lot.W, D: lot.D,
			})
		}
		districts = append(districts, sd)
	}
	grid := protocol.SnapshotGrid{Unit: c.Grid.Unit, RoadWidth: c.Grid.RoadWidth}
	return protocol.CitySnapshot{
		Name:      c.Name,
		CityID:    c.CityID,
		Grid:      &grid,
		Districts: districts,
		Buildings: buildings,
	}
}
