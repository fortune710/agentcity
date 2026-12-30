package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMapTestFileToSource(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in, want string
	}{
		{"foo.test.ts", "foo.ts"},
		{"src/foo.spec.ts", "src/foo.ts"},
		{"foo.test.tsx", "foo.tsx"},
		{"foo.spec.jsx", "foo.jsx"},
		{"src/math.test.js", "src/math.js"},
		{"src/math.spec.js", "src/math.js"},
		{"internal/layout/packer_test.go", "internal/layout/packer.go"},
		{"tests/test_packer.py", "tests/packer.py"},
		{"pkg/packer_test.py", "pkg/packer.py"},
		{"internal/layout/packer.go", ""},
		{"README.md", ""},
		{"", ""},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, MapTestFileToSource(tt.in))
		})
	}
}

func TestMapReportToBuildings(t *testing.T) {
	t.Parallel()

	index := BuildingIndex{
		"internal/layout/packer.ts": "b_packer",
		"src/math.js":               "b_math",
		"internal/layout/packer.go": "b_go",
		"tests/packer.py":           "b_py",
	}

	t.Run("maps vitest file to building", func(t *testing.T) {
		t.Parallel()
		report := &Report{
			Source: "vitest",
			Cases: []Case{
				{Name: "places", File: "internal/layout/packer.test.ts", Status: CasePass},
				{Name: "overlap", File: "internal/layout/packer.test.ts", Status: CaseFail},
			},
		}
		got := MapReportToBuildings(report, index, nil)
		requireBuilding(t, got, "b_packer", StatusFail, []string{"overlap"})
	})

	t.Run("maps go test via sibling _test.go when file missing", func(t *testing.T) {
		t.Parallel()
		report := &Report{
			Source: "junit",
			Cases: []Case{
				{Name: "TestPackerPlaces", File: "internal/layout/packer_test.go", Status: CasePass},
			},
		}
		got := MapReportToBuildings(report, index, nil)
		requireBuilding(t, got, "b_go", StatusPass, nil)
	})

	t.Run("coverage map wins over naming convention", func(t *testing.T) {
		t.Parallel()
		report := &Report{
			Source: "vitest",
			Cases: []Case{
				{Name: "covers math", File: "internal/layout/packer.test.ts", Status: CaseFail},
			},
		}
		coverage := CoverageMap{"internal/layout/packer.test.ts": {"src/math.js"}}
		got := MapReportToBuildings(report, index, coverage)
		requireBuilding(t, got, "b_math", StatusFail, []string{"covers math"})
		_, mappedPacker := got["b_packer"]
		assert.False(t, mappedPacker)
	})

	t.Run("unmapped files stay unknown and are omitted", func(t *testing.T) {
		t.Parallel()
		report := &Report{
			Source: "vitest",
			Cases: []Case{
				{Name: "orphan", File: "unknown/orphan.test.ts", Status: CaseFail},
			},
		}
		got := MapReportToBuildings(report, index, nil)
		assert.Empty(t, got)
		assert.Equal(t, StatusUnknown, StatusForUnmapped())
	})

	t.Run("skipped-only cases do not update a building", func(t *testing.T) {
		t.Parallel()
		report := &Report{
			Source: "vitest",
			Cases: []Case{
				{Name: "later", File: "internal/layout/packer.test.ts", Status: CaseSkip},
			},
		}
		got := MapReportToBuildings(report, index, nil)
		assert.Empty(t, got)
	})

	t.Run("coverage map matches basename and suffix", func(t *testing.T) {
		t.Parallel()
		report := &Report{
			Source: "vitest",
			Cases:  []Case{{Name: "covers math", File: "/abs/src/math.test.js", Status: CasePass}},
		}
		got := MapReportToBuildings(report, index, CoverageMap{"math.test.js": {"src/math.js"}})
		requireBuilding(t, got, "b_math", StatusPass, nil)
	})

	t.Run("nil report yields no updates", func(t *testing.T) {
		t.Parallel()
		assert.Empty(t, MapReportToBuildings(nil, index, nil))
	})
}

func requireBuilding(t *testing.T, got map[string]BuildingUpdate, id string, status Status, failing []string) {
	t.Helper()
	upd, ok := got[id]
	assert.True(t, ok, "expected building %s", id)
	assert.Equal(t, status, upd.Status)
	assert.Equal(t, failing, upd.Failing)
}
