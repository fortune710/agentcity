package layout

import (
	"cmp"
	"math"
	"slices"
	"sort"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/metrics"
)

const (
	// lotOrigin is the inset of a district's first lot from its near corner.
	lotOrigin = 1.5
	// minCell is the smallest lot cell: a 2x2 lot plus a 1-unit alley.
	minCell = 3.0
	// clearance is the least space kept between a new building and its neighbours.
	clearance = 0.5
)

// shelf places rectangles left to right, wrapping into a new row past width.
type shelf struct {
	left, width, gap float64
	x, z, bottom     float64
}

func (s *shelf) place(w, d float64) (x, z float64) {
	if s.x > s.left && s.x+w > s.left+s.width {
		s.x, s.z = s.left, s.bottom+s.gap
	}
	x, z = s.x, s.z
	s.x += w + s.gap
	s.bottom = math.Max(s.bottom, z+d)
	return x, z
}

// squareWidth is the row width at which these rectangles pack roughly square.
func squareWidth(sizes []city.Bounds, gap float64) float64 {
	area, widest := 0.0, 0.0
	for _, r := range sizes {
		area += (r.W + gap) * (r.D + gap)
		widest = math.Max(widest, r.W)
	}
	return math.Max(widest, math.Sqrt(area))
}

// planDistrict gives every file its own lot, sized to its footprint, followed by
// the spare lots. Bounds and lots are relative to the district origin.
func planDistrict(files []FileSpec, spareRatio, roadWidth float64) (city.Bounds, []city.Bounds) {
	spare := int(float64(len(files))*spareRatio) + 2
	cells := make([]city.Bounds, 0, len(files)+spare)
	for _, f := range files {
		side := math.Max(float64(max(f.Footprint.W, f.Footprint.D))+1, minCell)
		cells = append(cells, city.Bounds{W: side, D: side})
	}
	for range spare {
		cells = append(cells, city.Bounds{W: minCell, D: minCell})
	}

	rows := &shelf{width: squareWidth(cells, 0)}
	right := 0.0
	lots := make([]city.Bounds, 0, len(cells))
	for _, c := range cells {
		x, z := rows.place(c.W, c.D)
		right = math.Max(right, x+c.W)
		lots = append(lots, city.Bounds{X: lotOrigin + x, Z: lotOrigin + z, W: c.W - 1, D: c.D - 1})
	}
	pad := math.Max(lotOrigin, roadWidth)
	return city.Bounds{W: right + pad*2, D: rows.bottom + pad*2}, lots
}

// deepestFirst orders new districts so that a deep one does not pad out a row of
// shallow ones.
func deepestFirst(plans map[string]city.District) []string {
	dirs := make([]string, 0, len(plans))
	for dir := range plans {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	slices.SortStableFunc(dirs, func(a, b string) int {
		return cmp.Compare(plans[b].Bounds.D, plans[a].Bounds.D)
	})
	return dirs
}

// districtShelf starts where districts that are not in city.json yet go: the
// origin for a new city, otherwise after the last row, so that nothing already
// placed moves or is covered.
func districtShelf(prev *city.City, added []city.Bounds, gap float64) *shelf {
	if prev == nil || len(prev.Districts) == 0 {
		return &shelf{width: squareWidth(added, gap), gap: gap}
	}
	used := buildingRects(prev)
	sizes := append([]city.Bounds(nil), added...)
	lastRow := 0.0
	for _, d := range prev.Districts {
		used = append(used, d.Bounds)
		sizes = append(sizes, d.Bounds)
		lastRow = math.Max(lastRow, d.Bounds.Z)
	}
	left, right, bottom, next := math.Inf(1), 0.0, 0.0, 0.0
	for _, r := range used {
		left = math.Min(left, r.X)
		right = math.Max(right, r.X+r.W)
		bottom = math.Max(bottom, r.Z+r.D)
		if r.Z+r.D > lastRow {
			next = math.Max(next, r.X+r.W+gap)
		}
	}
	width := math.Max(right-left, squareWidth(sizes, gap))
	return &shelf{left: left, width: width, gap: gap, x: next, z: lastRow, bottom: bottom}
}

func buildingRects(c *city.City) []city.Bounds {
	if c == nil {
		return nil
	}
	out := make([]city.Bounds, 0, len(c.Buildings))
	for _, b := range c.Buildings {
		out = append(out, city.Bounds{
			X: b.Pos.X, Z: b.Pos.Z, W: float64(b.Footprint.W), D: float64(b.Footprint.D),
		})
	}
	return out
}

// occupancy is the ground that new buildings must keep off.
type occupancy struct {
	buildings []city.Bounds
	districts map[string]city.Bounds // by folder path
}

// claim puts a footprint on the district's first free spare lot, or failing that
// on free ground, growing the district without moving its origin.
func (o *occupancy) claim(d *city.District, fp metrics.Footprint) city.Pos {
	w, depth := float64(fp.W), float64(fp.D)
	for i, lot := range d.SpareLots {
		r := city.Bounds{X: lot.X, Z: lot.Z, W: w, D: depth}
		inside := r.X+w <= d.Bounds.X+d.Bounds.W && r.Z+depth <= d.Bounds.Z+d.Bounds.D
		if _, hit := firstOverlap(o.buildings, r); hit || !inside {
			continue
		}
		d.SpareLots = append(d.SpareLots[:i:i], d.SpareLots[i+1:]...)
		o.buildings = append(o.buildings, r)
		return city.Pos{X: r.X, Z: r.Z}
	}
	r := o.freeSpot(d, w, depth)
	o.buildings = append(o.buildings, r)
	d.Bounds.W = math.Max(d.Bounds.W, r.X+r.W-d.Bounds.X)
	d.Bounds.D = math.Max(d.Bounds.D, r.Z+r.D-d.Bounds.Z)
	o.districts[d.Path] = d.Bounds
	return city.Pos{X: r.X, Z: r.Z}
}

// freeSpot scans the district's width row by row, downwards, for ground that no
// building or other district covers.
func (o *occupancy) freeSpot(d *city.District, w, depth float64) city.Bounds {
	others := make([]city.Bounds, 0, len(o.districts))
	for p, b := range o.districts {
		if p != d.Path {
			others = append(others, b)
		}
	}
	left := d.Bounds.X + lotOrigin
	right := math.Max(d.Bounds.X+d.Bounds.W, left+w)
	r := city.Bounds{Z: d.Bounds.Z + lotOrigin, W: w, D: depth}
	for {
		nextZ := math.Inf(1)
		for r.X = left; r.X+w <= right; {
			hit, ok := firstOverlap(o.buildings, r)
			if !ok {
				hit, ok = lowestOverlap(others, r)
			}
			if !ok {
				return r
			}
			r.X = hit.X + hit.W + 1
			nextZ = math.Min(nextZ, hit.Z+hit.D+1)
		}
		r.Z = nextZ
	}
}

func overlaps(a, b city.Bounds) bool {
	return a.X < b.X+b.W+clearance && b.X < a.X+a.W+clearance &&
		a.Z < b.Z+b.D+clearance && b.Z < a.Z+a.D+clearance
}

func firstOverlap(rects []city.Bounds, r city.Bounds) (city.Bounds, bool) {
	for _, other := range rects {
		if overlaps(r, other) {
			return other, true
		}
	}
	return city.Bounds{}, false
}

// lowestOverlap picks a deterministic hit from rects gathered in map order.
func lowestOverlap(rects []city.Bounds, r city.Bounds) (city.Bounds, bool) {
	var best city.Bounds
	found := false
	for _, o := range rects {
		if !overlaps(r, o) {
			continue
		}
		end, bestEnd := o.Z+o.D, best.Z+best.D
		if !found || end < bestEnd || (end == bestEnd && o.X+o.W > best.X+best.W) {
			best, found = o, true
		}
	}
	return best, found
}
