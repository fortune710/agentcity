package citysync

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
)

func ptr(s string) *string { return &s }

func lot(id, path string, x, z float64) city.Building {
	b := city.Building{
		ID: id, DistrictID: "dst_core", Pos: city.Pos{X: x, Z: z},
		Footprint: city.Footprint{W: 1, D: 1}, LotStatus: "occupied",
	}
	if path == "" {
		b.LotStatus, b.PreviousPath = "empty", "old/"+id
		return b
	}
	b.Path = ptr(path)
	return b
}

func aCity(buildings ...city.Building) *city.City {
	return &city.City{
		Version: 1, Name: "demo", Grid: city.Grid{Unit: 1, RoadWidth: 2},
		Districts: []city.District{{ID: "dst_core", Path: "core", Bounds: city.Bounds{W: 16, D: 12}}},
		Buildings: buildings,
	}
}

func aDocument(buildings ...city.Building) Document {
	metrics := map[string]Metrics{}
	for _, b := range buildings {
		if b.Path != nil {
			metrics[*b.Path] = Metrics{LOC: 10, Bytes: 200, Language: "go", Tier: "house"}
		}
	}
	return NewDocument(aCity(buildings...), metrics)
}

func TestNewDocumentKeepsEveryLotEvenWhenIDsRepeat(t *testing.T) {
	// A file that moved folders leaves an empty lot under the id it took along.
	moved, empty := lot("b_1", "core/new.go", 5, 5), lot("b_1", "", 1, 1)
	doc := NewDocument(aCity(empty, moved), map[string]Metrics{"core/new.go": {LOC: 3}})

	require.Len(t, doc.Buildings, 2)
	assert.Equal(t, ptr("core/new.go"), doc.Buildings["b_1"].Path, "the occupied lot keeps the plain id")
	assert.Equal(t, 3, doc.Buildings["b_1"].Metrics.LOC)
	for key, b := range doc.Buildings {
		if key != "b_1" {
			assert.Regexp(t, `^b_1\.[0-9a-f]{8}$`, key)
			assert.Nil(t, b.Path)
		}
	}
	assert.Equal(t, doc, NewDocument(aCity(moved, empty), map[string]Metrics{"core/new.go": {LOC: 3}}),
		"the order in city.json does not matter")

	twice := aCity(lot("b_1", "a.go", 0, 0))
	twice.Districts = append(twice.Districts, city.District{ID: "dst_core", Path: "co/re"})
	assert.Len(t, NewDocument(twice, nil).Districts, 2)
	assert.Empty(t, NewDocument(aCity(), nil).Buildings)
	assert.Equal(t, "demo", doc.Name)
}

func TestLotKeysDoNotDependOnTheOtherLots(t *testing.T) {
	// Ids are short, so two files can come to share one. A key that counted
	// them would move to another file when one is added, and a merge would then
	// pair different files.
	m, z := lot("b_1", "m.go", 0, 0), lot("b_1", "z.go", 2, 0)
	before := NewDocument(aCity(m, z), nil)
	after := NewDocument(aCity(m, z, lot("b_1", "a.go", 4, 0)), nil)
	require.Len(t, after.Buildings, 3)
	for key, b := range before.Buildings {
		assert.Equal(t, b.Path, after.Buildings[key].Path, key)
	}
	require.NoError(t, after.Validate())

	// The same holds for folders whose names make the same district id.
	shared := aCity()
	shared.Districts = []city.District{{ID: "dst_a_b", Path: "a-b"}, {ID: "dst_a_b", Path: "a_b"}}
	two := NewDocument(shared, nil)
	shared.Districts = append(shared.Districts, city.District{ID: "dst_a_b", Path: "a.b"})
	three := NewDocument(shared, nil)
	for key, d := range two.Districts {
		assert.Equal(t, d.Path, three.Districts[key].Path, key)
	}
	require.NoError(t, three.Validate())
}

func TestHashesTellLayoutFromMetrics(t *testing.T) {
	base := aDocument(lot("b_1", "core/a.go", 1, 1))
	counts := aDocument(lot("b_1", "core/a.go", 1, 1))
	grown := counts.Buildings["b_1"]
	grown.Metrics.LOC = 99
	counts.Buildings["b_1"] = grown
	moved := aDocument(lot("b_1", "core/a.go", 2, 1))

	assert.Equal(t, base.LayoutHash(), counts.LayoutHash())
	assert.NotEqual(t, base.MetricsHash(), counts.MetricsHash())
	assert.NotEqual(t, base.LayoutHash(), moved.LayoutHash())
	assert.Equal(t, base.MetricsHash(), moved.MetricsHash())
	assert.Len(t, base.LayoutHash(), 64)
}
