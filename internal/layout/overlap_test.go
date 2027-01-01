package layout

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"path"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/metrics"
)

func spec(p string, side int) FileSpec {
	return FileSpec{Path: p, Hash: "hash:" + p, Footprint: metrics.Footprint{W: side, D: side}}
}

// repack mirrors one load → rebuild → write cycle, including the JSON round trip.
func repack(t *testing.T, prev *city.City, files []FileSpec) *city.City {
	t.Helper()
	next, err := Pack(prev, files, PackOptions{})
	require.NoError(t, err)
	data, err := json.Marshal(next)
	require.NoError(t, err)
	parsed, err := city.ParseCityJSON(data)
	require.NoError(t, err)
	return parsed
}

func byFilePath(c *city.City) map[string]city.Building {
	out := map[string]city.Building{}
	for _, b := range c.Buildings {
		if b.LotStatus == "occupied" && b.Path != nil {
			out[*b.Path] = b
		}
	}
	return out
}

func overlaps(a, b city.Bounds) bool {
	const eps = 1e-9
	return a.X < b.X+b.W-eps && b.X < a.X+a.W-eps && a.Z < b.Z+b.D-eps && b.Z < a.Z+a.D-eps
}

func area(b city.Building) city.Bounds {
	return city.Bounds{X: b.Pos.X, Z: b.Pos.Z, W: float64(b.Footprint.W), D: float64(b.Footprint.D)}
}

func label(b city.Building) string {
	if b.Path == nil {
		return "empty lot of " + b.PreviousPath
	}
	return *b.Path
}

// assertSound checks that no two buildings or empty lots share ground, that no
// two buildings share an ID, and that no spare lot is offered on either or twice.
func assertSound(t *testing.T, c *city.City) {
	t.Helper()
	var taken []city.Building
	ids := map[string]string{}
	for _, b := range c.Buildings {
		if b.LotStatus == "occupied" {
			other, dup := ids[b.ID]
			assert.False(t, dup, "%s and %s share id %s", other, label(b), b.ID)
			ids[b.ID] = label(b)
		}
		for _, o := range taken {
			assert.False(t, overlaps(area(o), area(b)), "%s %v overlaps %s %v", label(o), area(o), label(b), area(b))
		}
		taken = append(taken, b)
	}
	var lots []city.Bounds
	for _, d := range c.Districts {
		for _, lot := range d.SpareLots {
			for _, b := range taken {
				assert.False(t, overlaps(lot, area(b)), "district %s offers %v under %s", d.Path, lot, label(b))
			}
			for _, o := range lots {
				assert.False(t, overlaps(lot, o), "spare lot %v offered twice", lot)
			}
			lots = append(lots, lot)
		}
	}
}

// assertTidy checks the district blocks of a city built without prior damage.
func assertTidy(t *testing.T, c *city.City) {
	t.Helper()
	for i, d := range c.Districts {
		for _, o := range c.Districts[i+1:] {
			assert.False(t, overlaps(d.Bounds, o.Bounds), "districts %s and %s overlap", d.Path, o.Path)
		}
	}
	for _, b := range c.Buildings {
		found := false
		for _, d := range c.Districts {
			if b.DistrictID != d.ID {
				continue
			}
			found = true
			a := area(b)
			inside := a.X >= d.Bounds.X && a.Z >= d.Bounds.Z &&
				a.X+a.W <= d.Bounds.X+d.Bounds.W && a.Z+a.D <= d.Bounds.Z+d.Bounds.D
			assert.True(t, inside, "%s %v outside district %s %v", label(b), a, d.Path, d.Bounds)
		}
		assert.True(t, found, "%s has no district", label(b))
	}
}

func TestPackAddedFilesNeverShareALot(t *testing.T) {
	files := []FileSpec{spec("main.go", 1)}
	c := repack(t, nil, files)
	first := byFilePath(c)["main.go"].Pos
	for i := range 4 {
		files = append(files, spec(fmt.Sprintf("f%d.go", i), 1))
		c = repack(t, c, files)
		assertSound(t, c)
		assertTidy(t, c)
	}
	assert.Equal(t, first, byFilePath(c)["main.go"].Pos)
	assert.Len(t, byFilePath(c), 5)
}

func TestPackUnchangedRebuildIsStable(t *testing.T) {
	files := []FileSpec{spec("main.go", 1)}
	first := repack(t, nil, files)
	second := repack(t, first, files)
	assertSound(t, second)
	assert.Equal(t, first, second)
}

func TestPackLargeFootprintsDoNotOverlap(t *testing.T) {
	var files []FileSpec
	for i := range 12 {
		files = append(files, spec(fmt.Sprintf("src/f%02d.go", i), i%6+1))
	}
	c := repack(t, nil, files)
	assertSound(t, c)
	assertTidy(t, c)
	for _, f := range files {
		assert.Equal(t, f.Footprint.W, byFilePath(c)[f.Path].Footprint.W, f.Path)
	}
}

func TestPackNeighbouringDistrictsDoNotOverlap(t *testing.T) {
	files := []FileSpec{spec("b/only.go", 1)}
	for i := range 40 {
		files = append(files, spec(fmt.Sprintf("a/f%02d.go", i), 1))
	}
	c := repack(t, nil, files)
	assertSound(t, c)
	assertTidy(t, c)
}

func TestPackNewFolderLeavesExistingDistrictInPlace(t *testing.T) {
	files := []FileSpec{spec("z/one.go", 1)}
	first := repack(t, nil, files)

	files = append(files, spec("a/two.go", 1))
	c := repack(t, first, files)
	files = append(files, spec("z/three.go", 1))
	c = repack(t, c, files)

	assertSound(t, c)
	assertTidy(t, c)
	assert.Equal(t, byFilePath(first)["z/one.go"].Pos, byFilePath(c)["z/one.go"].Pos)
}

func TestPackCopiedFileGetsItsOwnBuilding(t *testing.T) {
	original := spec("main.go", 1)
	first := repack(t, nil, []FileSpec{original})
	duplicate := original
	duplicate.Path = "copy.go"

	c := repack(t, first, []FileSpec{duplicate, original})

	assertSound(t, c)
	assert.Equal(t, byFilePath(first)["main.go"].ID, byFilePath(c)["main.go"].ID)
	assert.Equal(t, byFilePath(first)["main.go"].Pos, byFilePath(c)["main.go"].Pos)
}

func TestPackRecreatedFileGetsAFreshID(t *testing.T) {
	original := spec("a.go", 1)
	c := repack(t, nil, []FileSpec{original})
	renamed := original
	renamed.Path = "b.go"
	c = repack(t, c, []FileSpec{renamed})

	c = repack(t, c, []FileSpec{original, renamed})

	assertSound(t, c)
}

func TestPackGrownFileKeepsLotAndNeighbour(t *testing.T) {
	first := repack(t, nil, []FileSpec{spec("a.go", 1), spec("b.go", 1)})

	c := repack(t, first, []FileSpec{spec("a.go", 6), spec("b.go", 1)})

	assertSound(t, c)
	assert.Equal(t, byFilePath(first)["a.go"].Pos, byFilePath(c)["a.go"].Pos)
	assert.Equal(t, byFilePath(first)["b.go"], byFilePath(c)["b.go"])
	assert.Greater(t, byFilePath(c)["a.go"].Footprint.W, 1, "grows into the free ground it has")
}

func handBuilt(buildings ...city.Building) *city.City {
	return &city.City{
		Version: 1,
		Name:    "city",
		Grid:    city.Grid{Unit: 1, RoadWidth: 2},
		Districts: []city.District{{
			ID: "dst_root", Path: "root",
			Bounds:    city.Bounds{X: 0, Z: 0, W: 10, D: 7},
			SpareLots: []city.Bounds{{X: 1.5, Z: 1.5, W: 2, D: 2}},
		}},
		Buildings: buildings,
	}
}

func lotAt(id, p string, x, z float64, side int) city.Building {
	return city.Building{
		ID: id, Path: &p, DistrictID: "dst_root",
		Pos:       city.Pos{X: x, Z: z},
		Footprint: city.Footprint{W: side, D: side},
		LotStatus: "occupied",
	}
}

func TestPackGrowthNeverShrinksAnUnchangedNeighbour(t *testing.T) {
	prev := handBuilt(
		lotAt("b_low", "a.go", 1.5, 4.5, 1),
		lotAt("b_high", "b.go", 4.1, 1.5, 5),
	)

	c := repack(t, prev, []FileSpec{spec("a.go", 6), spec("b.go", 5)})

	assertSound(t, c)
	assert.Equal(t, prev.Buildings[1].Footprint, byFilePath(c)["b.go"].Footprint)
}

func TestPackRepairsStackedBuildings(t *testing.T) {
	broken := handBuilt(
		lotAt("b_f0", "f0.go", 1.5, 1.5, 1),
		lotAt("b_f1", "f1.go", 1.5, 1.5, 1),
		lotAt("b_lone", "lone.go", 4.1, 1.5, 1),
		lotAt("b_main", "main.go", 1.5, 1.5, 1),
	)
	files := []FileSpec{spec("f0.go", 1), spec("f1.go", 1), spec("lone.go", 1), spec("main.go", 1)}

	c := repack(t, broken, files)

	assertSound(t, c)
	got := byFilePath(c)
	assert.Equal(t, city.Pos{X: 1.5, Z: 1.5}, got["f0.go"].Pos, "first listed keeps the lot")
	assert.Equal(t, city.Pos{X: 4.1, Z: 1.5}, got["lone.go"].Pos, "healthy buildings do not move")
	for _, b := range broken.Buildings {
		assert.Equal(t, b.ID, got[*b.Path].ID, *b.Path)
	}
	assert.Equal(t, c, repack(t, c, files), "a repaired city stays put")
}

func TestPackRepairKeepsPinnedBuildingInPlace(t *testing.T) {
	broken := handBuilt(
		lotAt("b_f0", "f0.go", 1.5, 1.5, 1),
		lotAt("b_main", "main.go", 1.5, 1.5, 1),
	)
	broken.Overrides.PinnedBuildings = []string{"b_main"}

	c := repack(t, broken, []FileSpec{spec("f0.go", 1), spec("main.go", 1)})

	assertSound(t, c)
	assert.Equal(t, city.Pos{X: 1.5, Z: 1.5}, byFilePath(c)["main.go"].Pos)
}

func TestPackRepairShrinksOverlappingNeighboursInsteadOfMoving(t *testing.T) {
	broken := handBuilt(
		lotAt("b_a", "a.go", 1.5, 1.5, 3),
		lotAt("b_b", "b.go", 4.1, 1.5, 3),
		lotAt("b_c", "c.go", 6.7, 1.5, 3),
	)

	c := repack(t, broken, []FileSpec{spec("a.go", 3), spec("b.go", 3), spec("c.go", 3)})

	assertSound(t, c)
	for _, b := range broken.Buildings {
		assert.Equal(t, b.Pos, byFilePath(c)[*b.Path].Pos, *b.Path)
	}
}

// TestPackSurvivesRandomEditing drives many rebuilds of one city through adds,
// deletes, copies, renames, cross-folder moves and size changes.
func TestPackSurvivesRandomEditing(t *testing.T) {
	rng := rand.New(rand.NewSource(1)) //nolint:gosec // reproducible test data
	folders := []string{"", "cmd", "internal/a", "web", "aaa"}
	files := []FileSpec{spec("main.go", 2)}
	c := repack(t, nil, files)
	for step := range 300 {
		before := byFilePath(c)
		lotsBefore := emptyLots(c)
		renamedFrom, renamedTo := "", ""
		i := rng.Intn(len(files))
		name := path.Join(folders[rng.Intn(len(folders))], fmt.Sprintf("f%d.go", step))
		switch op := rng.Intn(10); {
		case op < 4:
			files = append(files, spec(name, rng.Intn(6)+1))
		case op < 5:
			dup := files[i]
			dup.Path = name
			files = append(files, dup)
		case op < 6 && len(files) > 1:
			files = append(files[:i], files[i+1:]...)
		case op < 7:
			renamedFrom = files[i].Path
			renamedTo = path.Join(path.Dir(renamedFrom), fmt.Sprintf("r%d.go", step))
			files[i].Path = renamedTo
		case op < 8:
			files[i].Path = name
		default:
			side := rng.Intn(6) + 1
			files[i].Footprint = metrics.Footprint{W: side, D: side}
		}

		c = repack(t, c, files)

		after := byFilePath(c)
		for _, lot := range lotsBefore {
			require.Contains(t, emptyLots(c), lot, "step %d lost a lot", step)
		}
		require.Len(t, after, len(files), "step %d", step)
		for p, b := range before {
			if p == renamedFrom {
				p = renamedTo
			}
			if now, ok := after[p]; ok {
				require.Equal(t, b.Pos, now.Pos, "step %d moved %s", step, p)
			}
		}
		assertSound(t, c)
		assertTidy(t, c)
		if t.Failed() {
			t.Fatalf("layout broke at step %d", step)
		}
	}
}
