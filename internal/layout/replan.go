package layout

import (
	"github.com/fortune710/agentcity/internal/city"
)

// ReplanOptions controls compaction behavior.
type ReplanOptions struct {
	Compact        bool
	DryRun         bool
	PreservePinned bool
}

// Replan reclaims empty lots and optionally compacts districts.
func Replan(c *city.City, opts ReplanOptions) (*city.City, error) {
	if c == nil {
		return &city.City{Version: 1, Name: "city", Grid: city.Grid{Unit: 1, RoadWidth: 2}}, nil
	}
	out := *c
	out.Buildings = append([]city.Building(nil), c.Buildings...)
	out.Districts = append([]city.District(nil), c.Districts...)

	if opts.DryRun || !opts.Compact {
		return &out, nil
	}

	pinned := map[string]bool{}
	if opts.PreservePinned {
		for _, id := range out.Overrides.PinnedBuildings {
			pinned[id] = true
		}
	}

	kept := make([]city.Building, 0, len(out.Buildings))
	for _, b := range out.Buildings {
		if b.LotStatus == "empty" && !pinned[b.ID] {
			// reclaim: drop empty lot entry
			continue
		}
		kept = append(kept, b)
	}
	out.Buildings = kept
	return &out, nil
}
