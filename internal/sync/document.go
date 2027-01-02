// Package citysync shares a city's layout and counts with a server. Source
// code never leaves the machine.
package citysync

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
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
	sharing := map[string]int{}
	for _, district := range districts {
		sharing[district.ID]++
	}
	for _, district := range districts {
		d.Districts[keyFor(d.Districts, district.ID, district.Path, sharing[district.ID] == 1)] = district
	}
	for i, key := range lotKeys(c.Buildings) {
		b := c.Buildings[i]
		d.Buildings[key] = Building{Building: b, Metrics: metrics[deref(b.Path)]}
	}
	return d
}

// lotKeys names each lot, keys[i] naming buildings[i]. A file that moves folders
// takes its id along and leaves an empty lot behind: the occupied one gets the
// plain id, whatever the order in city.json.
func lotKeys(buildings []city.Building) []string {
	order := make([]int, len(buildings))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int {
		a, b := buildings[i], buildings[j]
		return cmp.Or(
			cmp.Compare(boolInt(a.Path == nil), boolInt(b.Path == nil)),
			cmp.Compare(deref(a.Path), deref(b.Path)),
			cmp.Compare(a.Pos.X, b.Pos.X), cmp.Compare(a.Pos.Z, b.Pos.Z),
			cmp.Compare(a.PreviousPath, b.PreviousPath),
		)
	})
	occupied := map[string]int{}
	for _, b := range buildings {
		if b.Path != nil {
			occupied[b.ID]++
		}
	}
	keys := make([]string, len(buildings))
	taken := make(map[string]bool, len(buildings))
	for _, i := range order {
		b := buildings[i]
		alone, identity := occupied[b.ID] == 1, deref(b.Path)
		if b.Path == nil {
			alone = occupied[b.ID] == 0
			identity = fmt.Sprintf("%v,%v,%s", b.Pos.X, b.Pos.Z, b.PreviousPath)
		}
		keys[i] = keyFor(taken, b.ID, identity, alone)
		taken[keys[i]] = true
	}
	return keys
}

// keyFor names an item of the document by its id. Ids are short, so two can
// come to share one: a file that moves folders takes its id along, and two
// names can hash alike. Those take a suffix made from what the item is, so that
// a key does not move to another item when something else is added.
func keyFor[V any](taken map[string]V, id, identity string, alone bool) string {
	key := id
	for n := 0; ; n++ {
		if _, used := taken[key]; !used && (alone || n > 0) {
			return key
		}
		sum := sha256.Sum256([]byte(identity + strings.Repeat("+", n)))
		key = id + "." + hex.EncodeToString(sum[:4])
	}
}

// LayoutHash changes when anything but a count does.
func (d Document) LayoutHash() string {
	// A district's bounds and spare lots are redone by every layout run.
	districts := make(map[string][2]string, len(d.Districts))
	for key, district := range d.Districts {
		districts[key] = [2]string{district.ID, district.Path}
	}
	buildings := make(map[string]city.Building, len(d.Buildings))
	for key, b := range d.Buildings {
		buildings[key] = b.Building
	}
	return hashOf([]any{d.Name, d.Repo, d.Grid, d.Overrides, districts, buildings})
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
