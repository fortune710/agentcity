package server

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/metrics"
	citysync "github.com/fortune710/agentcity/internal/sync"
)

// measured is a city of one file with these counts.
func measured(loc int, bytes int64) citysync.Document {
	path := "a.go"
	return citysync.Document{Buildings: map[string]citysync.Building{
		"b_a": {Building: city.Building{ID: "b_a", Path: &path}, Metrics: citysync.Metrics{LOC: loc, Bytes: bytes}},
	}}
}

func TestImplausibleCounts(t *testing.T) {
	limits := Limits{}.withDefaults()
	for _, c := range []struct {
		loc   int
		bytes int64
		rule  string
	}{
		{0, 0, ""},
		{1, 1, ""}, // "a"
		{2, 3, ""}, // "a\nb"
		{2, 4, ""}, // "a\nb\n"
		{2, 2, "more_lines_than_bytes"},
		{10_000, 500, "more_lines_than_bytes"},
		{3_000_000, 60_000_000, "file_too_long"},
		{1, math.MaxInt64, ""},
	} {
		assert.Equal(t, c.rule, limits.broken(citysync.Document{}, measured(c.loc, c.bytes)), "%d lines in %d bytes", c.loc, c.bytes)
	}
}

func TestACityMayNotGrowPastItsLots(t *testing.T) {
	limits := Limits{CityLots: 2}.withDefaults()
	lots := func(n int) citysync.Document {
		d := citysync.Document{Buildings: map[string]citysync.Building{}}
		for i := range n {
			d.Buildings[string(rune('a'+i))] = citysync.Building{}
		}
		return d
	}
	assert.Empty(t, limits.broken(citysync.Document{}, lots(2)))
	assert.Equal(t, "too_many_buildings", limits.broken(citysync.Document{}, lots(3)))
	assert.Empty(t, limits.broken(lots(4), lots(3)), "a city over a lowered limit can still shrink")
	assert.Equal(t, "too_many_buildings", limits.broken(lots(3), lots(4)))
}

// FuzzSanityValidateMetrics: what the CLI counts in a file is never refused,
// and nothing is accepted that no file could measure.
func FuzzSanityValidateMetrics(f *testing.F) {
	f.Add("a.go", []byte("package a\n\nfunc A() {}\n"), 1, int64(1))
	f.Add("a.md", []byte("a\nb"), 10_000, int64(500))
	f.Add("a.py", []byte("\r\r\n# x\r\n"), -1, int64(-1))
	limits := Limits{}.withDefaults()
	f.Fuzz(func(t *testing.T, name string, content []byte, loc int, bytes int64) {
		honest := measured(metrics.CountLOC(name, content), int64(len(content)))
		if rule := limits.broken(citysync.Document{}, honest); rule != "" && len(content) < limits.FileLines {
			t.Errorf("refused %q: %s", content, rule)
		}
		claimed := limits.broken(citysync.Document{}, measured(loc, bytes)) == ""
		if claimed && loc > 0 && (bytes < 1 || int64(loc)-1 > bytes/2) {
			t.Errorf("accepted %d lines in %d bytes", loc, bytes)
		}
	})
}

// A city's districts and overrides are kept in one database record.
func TestTheCitysOwnRecordMustFitTheDatabase(t *testing.T) {
	limits := Limits{}.withDefaults()
	spare := func(n int) citysync.Document {
		d := measured(1, 1)
		d.Districts = map[string]city.District{"d_a": {ID: "d_a", SpareLots: make([]city.Bounds, n)}}
		return d
	}
	assert.Empty(t, limits.broken(citysync.Document{}, spare(10_000)))
	assert.Equal(t, "city_too_large", limits.broken(citysync.Document{}, spare(300_000)))
	pinned := measured(1, 1)
	for range 400_000 {
		pinned.Overrides.PinnedBuildings = append(pinned.Overrides.PinnedBuildings, "b_0123456789abcdef")
	}
	assert.Equal(t, "city_too_large", limits.broken(spare(1), pinned))
}
