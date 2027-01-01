package city

import "math"

// Lot grid inside a district. A Pos is a footprint's minimum corner.
const (
	lotInset = 1.5 // first lot's offset from the district corner
	lotStep  = 2.6 // distance between neighbouring lots
	lotSide  = 2.0 // side of a spare lot
)

// bucketSide is the cell size of Occupancy's spatial index.
const bucketSide = 8.0

// Occupancy records the ground already taken on the XZ plane, across all
// districts, so that no lot is handed out twice.
type Occupancy struct {
	buckets map[[2]int][]Bounds
	// rows is where Spot last succeeded. Rows above stay full until a Release.
	rows map[spotKey]float64
}

type spotKey struct {
	x, z, w   float64
	footprint Footprint
}

// NewOccupancy returns an Occupancy with all ground free.
func NewOccupancy() *Occupancy {
	return &Occupancy{buckets: map[[2]int][]Bounds{}, rows: map[spotKey]float64{}}
}

// Area is the ground covered by a footprint standing at p.
func Area(p Pos, f Footprint) Bounds {
	return Bounds{X: p.X, Z: p.Z, W: float64(f.W), D: float64(f.D)}
}

// Overlaps reports whether b and other share ground. Touching edges do not count.
func (b Bounds) Overlaps(other Bounds) bool {
	const eps = 1e-9
	return b.X < other.X+other.W-eps && other.X < b.X+b.W-eps &&
		b.Z < other.Z+other.D-eps && other.Z < b.Z+b.D-eps
}

// Take marks b as used.
func (o *Occupancy) Take(b Bounds) {
	for _, k := range bucketKeys(b) {
		o.buckets[k] = append(o.buckets[k], b)
	}
}

// Release undoes one Take of exactly b.
func (o *Occupancy) Release(b Bounds) {
	clear(o.rows)
	for _, k := range bucketKeys(b) {
		for i, taken := range o.buckets[k] {
			if taken == b {
				o.buckets[k] = append(o.buckets[k][:i], o.buckets[k][i+1:]...)
				break
			}
		}
	}
}

// Free reports whether no taken ground overlaps b.
func (o *Occupancy) Free(b Bounds) bool {
	for _, k := range bucketKeys(b) {
		for _, taken := range o.buckets[k] {
			if b.Overlaps(taken) {
				return false
			}
		}
	}
	return true
}

// Spot returns the first free position for f on the district's lot grid, row by
// row. It carries on below the district when the district is full, never
// sideways into its neighbours. It does not Take.
func (o *Occupancy) Spot(district Bounds, f Footprint) Pos {
	key := spotKey{x: district.X, z: district.Z, w: district.W, footprint: f}
	z, seen := o.rows[key]
	if !seen {
		z = district.Z + lotInset
	}
	right := district.X + district.W
	for ; ; z += lotStep {
		for x := district.X + lotInset; ; x += lotStep {
			p := Pos{X: x, Z: z}
			if o.Free(Area(p, f)) {
				o.rows[key] = z
				return p
			}
			if next := x + lotStep; next > right-lotSide || next+float64(f.W) > right {
				break
			}
		}
	}
}

// SpareLots takes and returns the free ones among the district's first n lots.
func (o *Occupancy) SpareLots(district Bounds, n int) []Bounds {
	out := make([]Bounds, 0, n)
	x, z := district.X+lotInset, district.Z+lotInset
	for range n {
		lot := Bounds{X: x, Z: z, W: lotSide, D: lotSide}
		if o.Free(lot) {
			o.Take(lot)
			out = append(out, lot)
		}
		x += lotStep
		if x > district.X+district.W-lotSide {
			x = district.X + lotInset
			z += lotStep
		}
	}
	return out
}

func bucketKeys(b Bounds) [][2]int {
	cell := func(v float64) int { return int(math.Floor(v / bucketSide)) }
	var keys [][2]int
	for i := cell(b.X); i <= cell(b.X+b.W); i++ {
		for j := cell(b.Z); j <= cell(b.Z+b.D); j++ {
			keys = append(keys, [2]int{i, j})
		}
	}
	return keys
}
