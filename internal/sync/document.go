// Package citysync shares a city's layout and counts with a server. Source
// code never leaves the machine.
package citysync

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/fortune710/agentcity/internal/city"
)

// Document is everything a sync shares about a city. Lots and districts are
// keyed, so that a patch can name the one it changes.
type Document struct {
	Name      string                   `json:"name"`
	Repo      *string                  `json:"repo"`      // null without git
	CommitSHA *string                  `json:"commitSha"` // null without git
	Grid      city.Grid                `json:"grid"`
	Overrides city.Overrides           `json:"overrides"`
	Districts map[string]city.District `json:"districts"`
	Buildings map[string]Building      `json:"buildings"`
}

// Building is a lot and what stands on it.
type Building struct {
	city.Building
	Metrics Metrics `json:"metrics"`
}

// Metrics are the counts for one file.
type Metrics struct {
	LOC      int    `json:"loc"`
	Bytes    int64  `json:"bytes"`
	Language string `json:"language"`
	Tier     string `json:"tier"`
}

// NewDocument describes c. metrics are keyed by file path.
func NewDocument(c *city.City, metrics map[string]Metrics) Document {
	d := Document{
		Name: c.Name, Grid: c.Grid, Overrides: c.Overrides,
		Districts: make(map[string]city.District, len(c.Districts)),
		Buildings: make(map[string]Building, len(c.Buildings)),
	}
	districts := slices.Clone(c.Districts)
	slices.SortStableFunc(districts, func(a, b city.District) int { return strings.Compare(a.Path, b.Path) })
	for _, district := range districts {
		d.Districts[freeKey(d.Districts, district.ID)] = district
	}
	// Two lots can share an id: a file that moves folders takes its id along and
	// leaves an empty lot behind. The occupied one gets the plain key.
	buildings := slices.Clone(c.Buildings)
	slices.SortStableFunc(buildings, func(a, b city.Building) int {
		return cmp.Or(
			cmp.Compare(boolInt(a.Path == nil), boolInt(b.Path == nil)),
			cmp.Compare(deref(a.Path), deref(b.Path)),
			cmp.Compare(a.Pos.X, b.Pos.X), cmp.Compare(a.Pos.Z, b.Pos.Z),
			cmp.Compare(a.PreviousPath, b.PreviousPath),
		)
	})
	for _, b := range buildings {
		d.Buildings[freeKey(d.Buildings, b.ID)] = Building{Building: b, Metrics: metrics[deref(b.Path)]}
	}
	return d
}

// freeKey is id, or id.2 and so on when it is taken.
func freeKey[V any](m map[string]V, id string) string {
	key := id
	for n := 2; ; n++ {
		if _, taken := m[key]; !taken {
			return key
		}
		key = id + "." + strconv.Itoa(n)
	}
}

// LayoutHash changes when anything but a count does.
func (d Document) LayoutHash() string {
	buildings := make(map[string]city.Building, len(d.Buildings))
	for key, b := range d.Buildings {
		buildings[key] = b.Building
	}
	return hashOf([]any{d.Name, d.Repo, d.Grid, d.Overrides, d.Districts, buildings})
}

// MetricsHash changes when a count does.
func (d Document) MetricsHash() string {
	metrics := make(map[string]Metrics, len(d.Buildings))
	for key, b := range d.Buildings {
		metrics[key] = b.Metrics
	}
	return hashOf(metrics)
}

func hashOf(v any) string {
	raw, _ := json.Marshal(v) // these types always encode; map keys come out sorted
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
