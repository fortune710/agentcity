package layout

import (
	"fmt"
	"math"

	"github.com/fortune710/agentcity/internal/city"
)

// continuations pairs each file with the previous building it carries on: by
// path, or else by content hash with a building whose path is gone (a rename or
// move). A previous building carries on at most once, so a copy of a file that
// is still there gets a building of its own. The result maps file path to an
// index in prev.Buildings.
func continuations(prev *city.City, files []FileSpec, mem map[string]string) map[string]int {
	out := map[string]int{}
	if prev == nil {
		return out
	}
	current := map[string]bool{}
	for _, f := range files {
		current[f.Path] = true
	}

	byPath := map[string]int{}
	orphans := map[string][]int{}
	for i, b := range prev.Buildings {
		if b.LotStatus != "occupied" || b.Path == nil {
			continue
		}
		if current[*b.Path] {
			byPath[*b.Path] = i
			continue
		}
		hash := mem[*b.Path]
		if hash == "" {
			hash = mem[b.ID]
		}
		if hash != "" {
			orphans[hash] = append(orphans[hash], i)
		}
	}

	for _, f := range files {
		if i, ok := byPath[f.Path]; ok {
			out[f.Path] = i
		} else if queue := orphans[f.Hash]; len(queue) > 0 {
			out[f.Path] = queue[0]
			orphans[f.Hash] = queue[1:]
		}
	}
	return out
}

// seat is the lot a previous building holds during one Pack.
type seat struct {
	footprint city.Footprint
	want      city.Footprint
	stays     bool // its file keeps the lot
}

// seatPrevious reserves the ground of previous buildings and empty lots before
// anything new is placed. Seats are keyed by index in prev.Buildings. Positions
// never change. A footprint grows only into free ground inside its district,
// whose right edges are given by district ID. A building with no seat has its
// corner under another building (a damaged city.json) and has to be placed
// again. The empty lots returned are the ones still reserved.
func seatPrevious(
	occ *city.Occupancy,
	prev *city.City,
	files []FileSpec,
	continued map[string]int,
	pinned map[string]bool,
	rightEdge map[string]float64,
) (map[int]*seat, []city.Building) {
	seats := map[int]*seat{}
	if prev == nil {
		return seats, nil
	}
	byIndex := map[int]FileSpec{}
	for _, f := range files {
		if i, ok := continued[f.Path]; ok {
			byIndex[i] = f
		}
	}

	var held, staying, leaving []int
	for i, b := range prev.Buildings {
		if b.LotStatus != "occupied" {
			continue
		}
		s := &seat{footprint: city.Footprint{W: 1, D: 1}, want: b.Footprint}
		if f, ok := byIndex[i]; ok && (pinned[b.ID] || sameDir(*b.Path, f.Path)) {
			s.stays = true
			s.want = city.Footprint{W: f.Footprint.W, D: f.Footprint.D}
		}
		seats[i] = s
		switch {
		case pinned[b.ID]:
			held = append(held, i)
		case s.stays:
			staying = append(staying, i)
		default:
			leaving = append(leaving, i)
		}
	}

	// Corners first: pinned buildings win a contested one, then those staying.
	order := append(append(append([]int(nil), held...), staying...), leaving...)
	for _, i := range order {
		corner := city.Area(prev.Buildings[i].Pos, seats[i].footprint)
		if !pinned[prev.Buildings[i].ID] && !occ.Free(corner) {
			delete(seats, i)
			continue
		}
		occ.Take(corner)
	}

	grow := func(i int, limit city.Footprint) {
		s, b := seats[i], prev.Buildings[i]
		pos := b.Pos
		edge := math.Max(rightEdge[b.DistrictID], pos.X+float64(b.Footprint.W))
		occ.Release(city.Area(pos, s.footprint))
		for s.footprint.W < limit.W || s.footprint.D < limit.D {
			next := city.Footprint{W: s.footprint.W, D: s.footprint.D}
			if next.W < limit.W {
				next.W++
			}
			if next.D < limit.D {
				next.D++
			}
			area := city.Area(pos, next)
			if area.X+area.W > edge || !occ.Free(area) {
				break
			}
			s.footprint = next
		}
		occ.Take(city.Area(pos, s.footprint))
	}
	// Everyone first regains the ground they already held, so that a file that
	// grew cannot squeeze a neighbour that did not change.
	for _, i := range order {
		if s, ok := seats[i]; ok {
			had := prev.Buildings[i].Footprint
			grow(i, city.Footprint{W: min(had.W, s.want.W), D: min(had.D, s.want.D)})
		}
	}
	// Empty lots stay reserved until replan. One that a building already stands
	// on, as in a city.json written before lots were reserved, is dropped.
	var lots []city.Building
	for _, b := range prev.Buildings {
		if area := city.Area(b.Pos, b.Footprint); b.LotStatus == "empty" && occ.Free(area) {
			occ.Take(area)
			lots = append(lots, b)
		}
	}
	for _, i := range order {
		if s, ok := seats[i]; ok && s.stays {
			grow(i, s.want)
		}
	}
	return seats, lots
}

// districtBounds lines the district blocks up along X. A district that already
// exists keeps its corner, so its buildings stay inside it, and widens only into
// free room. A new one goes to the right of everything already there.
func districtBounds(
	prev *city.City,
	dirs []string,
	want map[string]city.Bounds,
	roadWidth float64,
) map[string]city.Bounds {
	gap := math.Max(2.5, roadWidth+1)
	old := map[string]city.Bounds{}
	nextX := 0.0
	if prev != nil {
		for _, d := range prev.Districts {
			old[d.Path] = d.Bounds
			nextX = math.Max(nextX, d.Bounds.X+d.Bounds.W+gap)
		}
		for _, b := range prev.Buildings {
			nextX = math.Max(nextX, b.Pos.X+float64(b.Footprint.W)+gap)
		}
	}

	out := map[string]city.Bounds{}
	for _, dir := range dirs {
		b, ok := old[dir]
		if !ok {
			continue
		}
		room := math.Inf(1)
		for _, other := range old {
			if other.X > b.X {
				room = math.Min(room, other.X-gap-b.X)
			}
		}
		b.W = math.Max(b.W, math.Min(want[dir].W, room))
		b.D = want[dir].D
		out[dir] = b
		nextX = math.Max(nextX, b.X+b.W+gap)
	}
	for _, dir := range dirs {
		if _, ok := out[dir]; ok {
			continue
		}
		b := want[dir]
		b.X = nextX
		out[dir] = b
		nextX += b.W + gap
	}
	return out
}

// districtsInUse lists the IDs of districts with a building or an empty lot.
func districtsInUse(buildings []city.Building) map[string]bool {
	used := map[string]bool{}
	for _, b := range buildings {
		used[b.DistrictID] = true
	}
	return used
}

// vacate is the empty lot a building leaves behind.
func vacate(b city.Building, footprint city.Footprint) city.Building {
	if b.Path != nil {
		b.PreviousPath = *b.Path
	}
	b.Path = nil
	b.Footprint = footprint
	b.LotStatus = "empty"
	return b
}

// freshID derives a building id from seed that no other building holds.
func freshID(seed string, taken map[string]bool) string {
	id := city.NewBuildingID(seed)
	for n := 2; taken[id]; n++ {
		id = city.NewBuildingID(fmt.Sprintf("%s|%d", seed, n))
	}
	taken[id] = true
	return id
}
