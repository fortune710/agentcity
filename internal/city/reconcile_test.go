package city

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/metrics"
	"github.com/fortune710/agentcity/internal/scanner"
)

func strPtr(s string) *string { return &s }

func baseCity() *City {
	return &City{
		Version: 1,
		Name:    "demo",
		Grid:    Grid{Unit: 1, RoadWidth: 2},
		Districts: []District{{
			ID:     "dst_src",
			Path:   "src",
			Bounds: Bounds{X: 0, Z: 0, W: 24, D: 20},
			SpareLots: []Bounds{
				{X: 18, Z: 12, W: 4, D: 4},
				{X: 20, Z: 16, W: 4, D: 4},
			},
		}},
		Buildings: []Building{{
			ID:         "b_keep01",
			Path:       strPtr("src/keep.go"),
			DistrictID: "dst_src",
			Pos:        Pos{X: 4, Z: 4},
			Footprint:  Footprint{W: 2, D: 2},
			LotStatus:  "occupied",
		}},
	}
}

func scannedFile(root, rel, hash string) scanner.File {
	return scanner.File{
		RelPath: rel,
		AbsPath: filepath.Join(root, filepath.FromSlash(rel)),
		Hash:    hash,
	}
}

func metric(loc int, hash string, side int) metrics.FileMetrics {
	return metrics.FileMetrics{
		LOC:       loc,
		Language:  "go",
		Hash:      hash,
		Footprint: metrics.Footprint{W: side, D: side},
	}
}

func findingCodes(findings []Finding) []string {
	out := make([]string, len(findings))
	for i, f := range findings {
		out[i] = string(f.Code)
	}
	return out
}

func buildingPaths(c *City) []string {
	var out []string
	for _, b := range c.Buildings {
		if b.Path != nil {
			out = append(out, *b.Path)
		}
	}
	return out
}

func TestReconcileNilCity(t *testing.T) {
	_, err := Reconcile(nil, nil, nil)
	require.Error(t, err)
}

func TestReconcileHonestCityNoFindings(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\n"), 0o600))

	city := baseCity()
	scanned := []scanner.File{scannedFile(root, "src/keep.go", "h-keep")}
	mets := map[string]metrics.FileMetrics{"src/keep.go": metric(1, "h-keep", 2)}

	res, err := Reconcile(city, scanned, mets)
	require.NoError(t, err)
	assert.Empty(t, res.Findings)
	assert.Equal(t, []string{"src/keep.go"}, buildingPaths(res.City))
	assert.Equal(t, 1, res.TotalLOC)
}

func TestReconcileDropsFakeBuilding(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\n"), 0o600))

	city := baseCity()
	city.Buildings = append(city.Buildings, Building{
		ID:         "b_fake01",
		Path:       strPtr("src/ghost.go"),
		DistrictID: "dst_src",
		Pos:        Pos{X: 8, Z: 4},
		Footprint:  Footprint{W: 1, D: 1},
		LotStatus:  "occupied",
	})
	scanned := []scanner.File{scannedFile(root, "src/keep.go", "h-keep")}
	mets := map[string]metrics.FileMetrics{"src/keep.go": metric(1, "h-keep", 2)}

	res, err := Reconcile(city, scanned, mets)
	require.NoError(t, err)
	assert.Equal(t, []string{"src/keep.go"}, buildingPaths(res.City))
	require.NotEmpty(t, res.Findings)
	assert.Contains(t, findingCodes(res.Findings), string(FindingFakeBuilding))
	assert.Equal(t, FindingFakeBuilding, res.Findings[0].Code)
	assert.Equal(t, "src/ghost.go", res.Findings[0].Path)
}

func TestReconcileRestoresMissingFileIntoSpareLot(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "src", "added.go"), []byte("package src\nfunc A() {}\n"), 0o600))

	city := baseCity()
	scanned := []scanner.File{
		scannedFile(root, "src/added.go", "h-added"),
		scannedFile(root, "src/keep.go", "h-keep"),
	}
	mets := map[string]metrics.FileMetrics{
		"src/keep.go":  metric(1, "h-keep", 2),
		"src/added.go": metric(2, "h-added", 1),
	}

	res, err := Reconcile(city, scanned, mets)
	require.NoError(t, err)
	assert.Contains(t, buildingPaths(res.City), "src/added.go")
	assert.Contains(t, findingCodes(res.Findings), string(FindingMissingFile))

	var restored *Building
	for i := range res.City.Buildings {
		if res.City.Buildings[i].Path != nil && *res.City.Buildings[i].Path == "src/added.go" {
			restored = &res.City.Buildings[i]
		}
	}
	require.NotNil(t, restored)
	assert.Equal(t, "occupied", restored.LotStatus)
	assert.Equal(t, "dst_src", restored.DistrictID)
	assert.Equal(t, 18.0, restored.Pos.X)
	assert.Equal(t, 12.0, restored.Pos.Z)
	assert.Equal(t, Footprint{W: 1, D: 1}, restored.Footprint)
	require.Len(t, res.City.Districts[0].SpareLots, 1)
	assert.Equal(t, 20.0, res.City.Districts[0].SpareLots[0].X)
}

func TestReconcileClampsInflatedFootprint(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\n"), 0o600))

	city := baseCity()
	city.Buildings[0].Footprint = Footprint{W: 20, D: 20}
	scanned := []scanner.File{scannedFile(root, "src/keep.go", "h-keep")}
	mets := map[string]metrics.FileMetrics{"src/keep.go": metric(1, "h-keep", 2)}

	res, err := Reconcile(city, scanned, mets)
	require.NoError(t, err)
	assert.Equal(t, Footprint{W: 2, D: 2}, res.City.Buildings[0].Footprint)
	assert.Contains(t, findingCodes(res.Findings), string(FindingFootprintClamped))
}

func TestReconcileClampsFootprintToHardRangeWithoutMetrics(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\n"), 0o600))

	city := baseCity()
	city.Buildings[0].Footprint = Footprint{W: 0, D: 9}
	scanned := []scanner.File{scannedFile(root, "src/keep.go", "h-keep")}

	res, err := Reconcile(city, scanned, nil)
	require.NoError(t, err)
	assert.Equal(t, Footprint{W: 1, D: 6}, res.City.Buildings[0].Footprint)
	assert.Contains(t, findingCodes(res.Findings), string(FindingFootprintClamped))
}

func TestReconcileDropsIgnoredAndBinaryInjections(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "node_modules", "pkg"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "node_modules", "pkg", "index.js"), []byte("export {}\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "manual.pdf"), []byte("%PDF-1.4\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "blob.bin"), []byte("a\x00b"), 0o600))

	city := baseCity()
	city.Buildings = append(city.Buildings,
		Building{ID: "b_ign001", Path: strPtr("node_modules/pkg/index.js"), DistrictID: "dst_src", Pos: Pos{X: 1, Z: 1}, Footprint: Footprint{W: 1, D: 1}, LotStatus: "occupied"},
		Building{ID: "b_pdf001", Path: strPtr("manual.pdf"), DistrictID: "dst_src", Pos: Pos{X: 2, Z: 1}, Footprint: Footprint{W: 1, D: 1}, LotStatus: "occupied"},
		Building{ID: "b_bin001", Path: strPtr("blob.bin"), DistrictID: "dst_src", Pos: Pos{X: 3, Z: 1}, Footprint: Footprint{W: 1, D: 1}, LotStatus: "occupied"},
	)
	scanned := []scanner.File{scannedFile(root, "src/keep.go", "h-keep")}
	mets := map[string]metrics.FileMetrics{"src/keep.go": metric(1, "h-keep", 2)}

	res, err := Reconcile(city, scanned, mets)
	require.NoError(t, err)
	assert.Equal(t, []string{"src/keep.go"}, buildingPaths(res.City))
	codes := findingCodes(res.Findings)
	assert.Equal(t, 3, countCode(codes, string(FindingIgnoredFileInjected)))
}

func TestReconcileFlagsDuplicateContentAndExcludesLOC(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
	body := []byte("package src\nfunc Dup() {}\n")
	require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), body, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "src", "copy.go"), body, 0o600))

	city := baseCity()
	city.Buildings = append(city.Buildings, Building{
		ID:         "b_copy01",
		Path:       strPtr("src/copy.go"),
		DistrictID: "dst_src",
		Pos:        Pos{X: 8, Z: 4},
		Footprint:  Footprint{W: 1, D: 1},
		LotStatus:  "occupied",
	})
	scanned := []scanner.File{
		scannedFile(root, "src/copy.go", "same-hash"),
		scannedFile(root, "src/keep.go", "same-hash"),
	}
	mets := map[string]metrics.FileMetrics{
		"src/keep.go": metric(2, "same-hash", 1),
		"src/copy.go": metric(2, "same-hash", 1),
	}

	res, err := Reconcile(city, scanned, mets)
	require.NoError(t, err)
	assert.Contains(t, findingCodes(res.Findings), string(FindingDuplicateFile))
	assert.Equal(t, 2, res.TotalLOC)
	assert.ElementsMatch(t, []string{"src/keep.go", "src/copy.go"}, buildingPaths(res.City))
}

func TestReconcilePreservesEmptyLots(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\n"), 0o600))

	city := baseCity()
	city.Buildings = append(city.Buildings, Building{
		ID:           "b_empty1",
		Path:         nil,
		PreviousPath: "src/legacy.go",
		DistrictID:   "dst_src",
		Pos:          Pos{X: 10, Z: 4},
		Footprint:    Footprint{W: 2, D: 2},
		LotStatus:    "empty",
	})
	scanned := []scanner.File{scannedFile(root, "src/keep.go", "h-keep")}
	mets := map[string]metrics.FileMetrics{"src/keep.go": metric(1, "h-keep", 2)}

	res, err := Reconcile(city, scanned, mets)
	require.NoError(t, err)
	require.Len(t, res.City.Buildings, 2)
	assert.Equal(t, "empty", res.City.Buildings[1].LotStatus)
	assert.Empty(t, res.Findings)
}

func TestReconcileCreatesDistrictWhenMissing(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "pkg"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "pkg", "new.go"), []byte("package pkg\n"), 0o600))

	city := &City{
		Version:   1,
		Name:      "demo",
		Grid:      Grid{Unit: 1, RoadWidth: 2},
		Districts: []District{},
		Buildings: []Building{},
	}
	scanned := []scanner.File{scannedFile(root, "pkg/new.go", "h-new")}
	mets := map[string]metrics.FileMetrics{"pkg/new.go": metric(1, "h-new", 1)}

	res, err := Reconcile(city, scanned, mets)
	require.NoError(t, err)
	require.Len(t, res.City.Districts, 1)
	assert.Equal(t, "pkg", res.City.Districts[0].Path)
	assert.Contains(t, buildingPaths(res.City), "pkg/new.go")
	assert.Contains(t, findingCodes(res.Findings), string(FindingMissingFile))
}

func TestReconcileDropsDuplicatePathEntries(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\n"), 0o600))

	city := baseCity()
	city.Buildings = append(city.Buildings, Building{
		ID:         "b_duppath",
		Path:       strPtr("src/keep.go"),
		DistrictID: "dst_src",
		Pos:        Pos{X: 9, Z: 4},
		Footprint:  Footprint{W: 1, D: 1},
		LotStatus:  "occupied",
	})
	scanned := []scanner.File{scannedFile(root, "src/keep.go", "h-keep")}
	mets := map[string]metrics.FileMetrics{"src/keep.go": metric(1, "h-keep", 2)}

	res, err := Reconcile(city, scanned, mets)
	require.NoError(t, err)
	assert.Equal(t, []string{"src/keep.go"}, buildingPaths(res.City))
	assert.Contains(t, findingCodes(res.Findings), string(FindingDuplicateFile))
}

func TestReconcileTableDrivenFindings(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "notes.pdf"), []byte("%PDF\n"), 0o600))

	cases := []struct {
		name     string
		mutate   func(*City)
		scanned  []scanner.File
		metrics  map[string]metrics.FileMetrics
		wantCode FindingCode
	}{
		{
			name: "fake",
			mutate: func(c *City) {
				c.Buildings = append(c.Buildings, Building{
					ID: "b_fake99", Path: strPtr("src/nope.go"), DistrictID: "dst_src",
					Pos: Pos{X: 1, Z: 1}, Footprint: Footprint{W: 1, D: 1}, LotStatus: "occupied",
				})
			},
			scanned:  []scanner.File{scannedFile(root, "src/keep.go", "h-keep")},
			metrics:  map[string]metrics.FileMetrics{"src/keep.go": metric(1, "h-keep", 2)},
			wantCode: FindingFakeBuilding,
		},
		{
			name: "ignored",
			mutate: func(c *City) {
				c.Buildings = append(c.Buildings, Building{
					ID: "b_pdf99", Path: strPtr("notes.pdf"), DistrictID: "dst_src",
					Pos: Pos{X: 1, Z: 1}, Footprint: Footprint{W: 1, D: 1}, LotStatus: "occupied",
				})
			},
			scanned:  []scanner.File{scannedFile(root, "src/keep.go", "h-keep")},
			metrics:  map[string]metrics.FileMetrics{"src/keep.go": metric(1, "h-keep", 2)},
			wantCode: FindingIgnoredFileInjected,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			city := baseCity()
			tc.mutate(city)
			res, err := Reconcile(city, tc.scanned, tc.metrics)
			require.NoError(t, err)
			assert.Contains(t, findingCodes(res.Findings), string(tc.wantCode))
		})
	}
}

func TestReconcileGitAndNonGitFixtures(t *testing.T) {
	for _, gitRepo := range []bool{false, true} {
		name := "nongit"
		if gitRepo {
			name = "git"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
			require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\nfunc Keep() {}\n"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(root, "src", "missing.go"), []byte("package src\nfunc Missing() {}\n"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(root, "skip.pdf"), []byte("%PDF-1.4\n"), 0o600))
			if gitRepo {
				runGit(t, root, "init")
				runGit(t, root, "add", "-A")
				runGit(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-m", "init")
			}

			scanned, err := scanner.Scan(root)
			require.NoError(t, err)
			require.NotEmpty(t, scanned)

			mets := map[string]metrics.FileMetrics{}
			for _, f := range scanned {
				src, err := os.ReadFile(f.AbsPath)
				require.NoError(t, err)
				fp := metrics.FootprintFromFuncs(metrics.EstimateFuncCount(src))
				mets[f.RelPath] = metrics.FileMetrics{
					LOC:       metrics.CountLOC(f.RelPath, src),
					Language:  metrics.DetectLanguage(f.RelPath),
					Hash:      f.Hash,
					Footprint: fp,
				}
			}

			city := baseCity()
			city.Buildings[0].Footprint = Footprint{W: 20, D: 20}
			city.Buildings = append(city.Buildings,
				Building{ID: "b_fake02", Path: strPtr("src/ghost.go"), DistrictID: "dst_src", Pos: Pos{X: 6, Z: 4}, Footprint: Footprint{W: 1, D: 1}, LotStatus: "occupied"},
				Building{ID: "b_pdf002", Path: strPtr("skip.pdf"), DistrictID: "dst_src", Pos: Pos{X: 7, Z: 4}, Footprint: Footprint{W: 1, D: 1}, LotStatus: "occupied"},
			)

			res, err := Reconcile(city, scanned, mets)
			require.NoError(t, err)
			codes := findingCodes(res.Findings)
			assert.Contains(t, codes, string(FindingFakeBuilding))
			assert.Contains(t, codes, string(FindingMissingFile))
			assert.Contains(t, codes, string(FindingFootprintClamped))
			assert.Contains(t, codes, string(FindingIgnoredFileInjected))
			assert.Contains(t, buildingPaths(res.City), "src/keep.go")
			assert.Contains(t, buildingPaths(res.City), "src/missing.go")
			assert.NotContains(t, buildingPaths(res.City), "src/ghost.go")
			assert.NotContains(t, buildingPaths(res.City), "skip.pdf")
			assert.LessOrEqual(t, res.City.Buildings[0].Footprint.W, 6)
			assert.GreaterOrEqual(t, res.City.Buildings[0].Footprint.W, 1)
		})
	}
}

func TestReconcileDoesNotInflateHonestFootprint(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\n"), 0o600))

	city := baseCity()
	city.Buildings[0].Footprint = Footprint{W: 1, D: 1}
	scanned := []scanner.File{scannedFile(root, "src/keep.go", "h-keep")}
	mets := map[string]metrics.FileMetrics{"src/keep.go": metric(1, "h-keep", 3)}

	res, err := Reconcile(city, scanned, mets)
	require.NoError(t, err)
	assert.Equal(t, Footprint{W: 1, D: 1}, res.City.Buildings[0].Footprint)
	assert.NotContains(t, findingCodes(res.Findings), string(FindingFootprintClamped))
}

func TestReconcileCoverageEdges(t *testing.T) {
	t.Run("skips empty scanned paths and clamps empty lots", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\n"), 0o600))

		city := baseCity()
		city.Buildings = append(city.Buildings, Building{
			ID: "b_empty2", Path: nil, DistrictID: "dst_src",
			Pos: Pos{X: 10, Z: 4}, Footprint: Footprint{W: 20, D: 0}, LotStatus: "empty",
		})
		scanned := []scanner.File{
			{RelPath: "", AbsPath: "", Hash: "skip"},
			scannedFile(root, "src/keep.go", "h-keep"),
		}
		res, err := Reconcile(city, scanned, map[string]metrics.FileMetrics{"src/keep.go": metric(1, "h-keep", 2)})
		require.NoError(t, err)
		assert.Equal(t, Footprint{W: 6, D: 1}, res.City.Buildings[1].Footprint)
		assert.Contains(t, findingCodes(res.Findings), string(FindingFootprintClamped))
	})

	t.Run("restores root file and uses bounds when no spare lots", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o600))
		city := &City{
			Version: 1, Name: "demo", Grid: Grid{Unit: 1, RoadWidth: 2},
			Districts: []District{{
				ID: "dst_root", Path: ".", Bounds: Bounds{X: 3, Z: 5, W: 10, D: 10},
			}},
		}
		res, err := Reconcile(city, []scanner.File{scannedFile(root, "main.go", "h-main")}, map[string]metrics.FileMetrics{
			"main.go": metric(1, "h-main", 1),
		})
		require.NoError(t, err)
		require.Len(t, res.City.Buildings, 1)
		assert.Equal(t, 3.0, res.City.Buildings[0].Pos.X)
		assert.Equal(t, 5.0, res.City.Buildings[0].Pos.Z)
	})

	t.Run("claims undersized spare lot when none fit", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(root, "src", "big.go"), []byte("package src\n"), 0o600))
		city := baseCity()
		city.Buildings = nil
		city.Districts[0].SpareLots = []Bounds{{X: 7, Z: 8, W: 1, D: 1}}
		res, err := Reconcile(city, []scanner.File{scannedFile(root, "src/big.go", "h-big")}, map[string]metrics.FileMetrics{
			"src/big.go": metric(4, "h-big", 3),
		})
		require.NoError(t, err)
		require.Len(t, res.City.Buildings, 1)
		assert.Equal(t, 7.0, res.City.Buildings[0].Pos.X)
		assert.Equal(t, Footprint{W: 3, D: 3}, res.City.Buildings[0].Footprint)
		assert.Empty(t, res.City.Districts[0].SpareLots)
	})

	t.Run("defaults missing metrics footprint and hash fallback", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(root, "src", "extra.go"), []byte("package src\n"), 0o600))
		city := baseCity()
		scanned := []scanner.File{
			{RelPath: "src/keep.go", AbsPath: filepath.Join(root, "src", "keep.go"), Hash: ""},
			{RelPath: "src/extra.go", AbsPath: filepath.Join(root, "src", "extra.go"), Hash: ""},
		}
		mets := map[string]metrics.FileMetrics{
			"src/keep.go":  {LOC: 3, Hash: "shared"},
			"src/extra.go": {LOC: 3, Hash: "shared"},
		}
		res, err := Reconcile(city, scanned, mets)
		require.NoError(t, err)
		assert.Equal(t, 3, res.TotalLOC)
		assert.Contains(t, findingCodes(res.Findings), string(FindingDuplicateFile))
		var extra Building
		for _, b := range res.City.Buildings {
			if b.Path != nil && *b.Path == "src/extra.go" {
				extra = b
			}
		}
		assert.Equal(t, Footprint{W: 1, D: 1}, extra.Footprint)
	})

	t.Run("classifies ignored paths without disk root", func(t *testing.T) {
		city := baseCity()
		city.Buildings = append(city.Buildings,
			Building{ID: "b_min001", Path: strPtr("app.min.js"), DistrictID: "dst_src", Footprint: Footprint{W: 1, D: 1}, LotStatus: "occupied"},
			Building{ID: "b_lock01", Path: strPtr("package-lock.json"), DistrictID: "dst_src", Footprint: Footprint{W: 1, D: 1}, LotStatus: "occupied"},
			Building{ID: "b_hid001", Path: strPtr(".secret/key.go"), DistrictID: "dst_src", Footprint: Footprint{W: 1, D: 1}, LotStatus: "occupied"},
			Building{ID: "b_nest01", Path: strPtr("web/node_modules/x.js"), DistrictID: "dst_src", Footprint: Footprint{W: 1, D: 1}, LotStatus: "occupied"},
			Building{ID: "b_css001", Path: strPtr("app.min.css"), DistrictID: "dst_src", Footprint: Footprint{W: 1, D: 1}, LotStatus: "occupied"},
		)
		scanned := []scanner.File{{RelPath: "src/keep.go", AbsPath: "src/keep.go", Hash: "h-keep"}}
		res, err := Reconcile(city, scanned, map[string]metrics.FileMetrics{"src/keep.go": metric(1, "h-keep", 2)})
		require.NoError(t, err)
		assert.Equal(t, 5, countCode(findingCodes(res.Findings), string(FindingIgnoredFileInjected)))
	})

	t.Run("drops directory injection when file exists as dir", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
		require.NoError(t, os.MkdirAll(filepath.Join(root, "pkg"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\n"), 0o600))
		city := baseCity()
		city.Buildings = append(city.Buildings, Building{
			ID: "b_dir001", Path: strPtr("pkg"), DistrictID: "dst_src",
			Footprint: Footprint{W: 1, D: 1}, LotStatus: "occupied",
		})
		res, err := Reconcile(city, []scanner.File{scannedFile(root, "src/keep.go", "h-keep")}, map[string]metrics.FileMetrics{
			"src/keep.go": metric(1, "h-keep", 2),
		})
		require.NoError(t, err)
		assert.Contains(t, findingCodes(res.Findings), string(FindingIgnoredFileInjected))
	})

	t.Run("occupied empty path treated as empty lot", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(root, "src"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(root, "src", "keep.go"), []byte("package src\n"), 0o600))
		city := baseCity()
		empty := ""
		city.Buildings = append(city.Buildings, Building{
			ID: "b_blank1", Path: &empty, DistrictID: "dst_src",
			Footprint: Footprint{W: 1, D: 1}, LotStatus: "occupied",
		})
		res, err := Reconcile(city, []scanner.File{scannedFile(root, "src/keep.go", "h-keep")}, nil)
		require.NoError(t, err)
		assert.Len(t, res.City.Buildings, 2)
	})

	t.Run("inferScanRoot unmatched abs path", func(t *testing.T) {
		city := baseCity()
		scanned := []scanner.File{{RelPath: "src/keep.go", AbsPath: "/tmp/other/place.go", Hash: "h-keep"}}
		_, err := Reconcile(city, scanned, map[string]metrics.FileMetrics{"src/keep.go": metric(1, "h-keep", 2)})
		require.NoError(t, err)
	})
}

func countCode(codes []string, want string) int {
	n := 0
	for _, c := range codes {
		if c == want {
			n++
		}
	}
	return n
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}
