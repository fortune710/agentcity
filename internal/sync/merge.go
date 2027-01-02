package citysync

import (
	"cmp"
	"maps"
	"math"
	"reflect"
	"slices"

	"github.com/fortune710/agentcity/internal/city"
)

// Merge reconciles what this machine changed (local) with what the server now
// holds (remote), where base is the document both started from. The same inputs
// always give the same city.
//
// What a file is and measures comes from this machine, which just read it.
// Where a building stands comes from the server, which others have already
// seen, unless someone has since pinned it elsewhere.
func Merge(base, local, remote Document) Document {
	local = sameFiles(local, remote)
	out := Document{
		Name:      pick(base.Name, local.Name, remote.Name),
		Repo:      pick(base.Repo, local.Repo, remote.Repo),
		CommitSHA: pick(base.CommitSHA, local.CommitSHA, remote.CommitSHA),
		Grid:      pick(base.Grid, local.Grid, remote.Grid),
		Overrides: mergeOverrides(base.Overrides, local.Overrides, remote.Overrides),
		Districts: mergeMap(base.Districts, local.Districts, remote.Districts, func(b, l, r city.District) city.District {
			return pick(b, r, l) // the shared layout wins
		}),
	}
	// insists reports whether a side pinned the building, or moved a pinned one.
	// A pin that has not been touched says nothing about the other side's move.
	insists := func(b, side Building, pins []string) bool {
		return slices.Contains(pins, side.ID) && (!reflect.DeepEqual(placement(side), placement(b)) ||
			!slices.Contains(base.Overrides.PinnedBuildings, side.ID))
	}
	out.Buildings = mergeMap(base.Buildings, local.Buildings, remote.Buildings, func(b, l, r Building) Building {
		// A lot's file and its counts come from one side together, so that a
		// rename and a delete cannot add up to a deleted file with a name.
		m := l
		switch {
		case reflect.DeepEqual(contents(l), contents(r)):
			m.Footprint = pick(b.Footprint, l.Footprint, r.Footprint)
			m.Metrics = pick(b.Metrics, l.Metrics, r.Metrics)
		case reflect.DeepEqual(contents(l), contents(b)): // only they changed it
			m.Path, m.PreviousPath, m.LotStatus = r.Path, r.PreviousPath, r.LotStatus
			m.Footprint, m.Metrics = r.Footprint, r.Metrics
		}
		var from Building
		switch {
		case insists(b, l, local.Overrides.PinnedBuildings):
			from = l
		case insists(b, r, remote.Overrides.PinnedBuildings):
			from = r
		default:
			from = pick(placement(b), placement(r), placement(l))
		}
		m.DistrictID, m.Pos = from.DistrictID, from.Pos
		return m
	})
	keepDistricts(&out, local, remote, base)
	claimLots(&out, remote)
	return out
}

// contents is the part of a building that says what stands there.
func contents(b Building) Building {
	return Building{Building: city.Building{Path: b.Path, PreviousPath: b.PreviousPath, LotStatus: b.LotStatus}}
}

// sameFiles gives the lots of d the keys and ids under which ref knows their
// files. An id is made from a file's first contents, so two machines can know
// one file by two ids. d is left as it is.
func sameFiles(d, ref Document) Document {
	known := map[string]string{} // path to key in ref
	for _, key := range keysOf(ref.Buildings) {
		if p := ref.Buildings[key].Path; p != nil {
			known[*p] = key
		}
	}
	out := d
	out.Buildings = maps.Clone(d.Buildings)
	for _, key := range keysOf(d.Buildings) {
		b := d.Buildings[key]
		theirs, ok := known[deref(b.Path)]
		if b.Path == nil || !ok || theirs == key || deref(ref.Buildings[key].Path) == *b.Path {
			continue
		}
		if _, taken := out.Buildings[theirs]; taken {
			continue
		}
		was := b.ID
		b.ID = ref.Buildings[theirs].ID
		delete(out.Buildings, key)
		out.Buildings[theirs] = b
		out.Overrides = renamed(out.Overrides, was, b.ID)
	}
	return out
}

// renamed returns the overrides with what named a lot naming it by its new id.
func renamed(o city.Overrides, was, is string) city.Overrides {
	if i := slices.Index(o.PinnedBuildings, was); i >= 0 {
		o.PinnedBuildings = slices.Clone(o.PinnedBuildings)
		o.PinnedBuildings[i] = is
	}
	if l, ok := o.Landmarks[was]; ok {
		o.Landmarks = maps.Clone(o.Landmarks)
		delete(o.Landmarks, was)
		o.Landmarks[is] = l
	}
	return o
}

// keysOf returns the keys of m in order, so that merges do not depend on chance.
func keysOf[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// keepDistricts brings back a district that one side removed while the other
// put a building in it.
func keepDistricts(d *Document, sides ...Document) {
	have := map[string]bool{}
	for _, district := range d.Districts {
		have[district.ID] = true
	}
	for _, b := range d.Buildings {
		for _, side := range sides {
			for _, key := range keysOf(side.Districts) {
				if district := side.Districts[key]; district.ID == b.DistrictID && !have[district.ID] {
					d.Districts[key], have[district.ID] = district, true
				}
			}
		}
	}
}

// placement is the part of a building that says where it stands.
func placement(b Building) Building {
	return Building{Building: city.Building{DistrictID: b.DistrictID, Pos: b.Pos}}
}

// pick takes mine unless only the other side changed.
func pick[T any](base, mine, other T) T {
	if reflect.DeepEqual(mine, base) {
		return other
	}
	return mine
}

// mergeMap merges by key. A side that removed an entry wins only if the other
// side left it as it was.
func mergeMap[V any](base, local, remote map[string]V, both func(b, l, r V) V) map[string]V {
	out := make(map[string]V, len(local))
	for key, l := range local {
		b, had := base[key]
		if r, has := remote[key]; has {
			out[key] = both(b, l, r)
		} else if !had || !reflect.DeepEqual(l, b) {
			out[key] = l
		}
	}
	for key, r := range remote {
		if _, has := local[key]; has {
			continue
		}
		if b, had := base[key]; !had || !reflect.DeepEqual(r, b) {
			out[key] = r
		}
	}
	return out
}

func mergeOverrides(base, local, remote city.Overrides) city.Overrides {
	landmarks := mergeMap(base.Landmarks, local.Landmarks, remote.Landmarks,
		func(b, l, r city.LandmarkOverride) city.LandmarkOverride { return pick(b, l, r) })
	districts := mergeMap(base.Districts, local.Districts, remote.Districts,
		func(b, l, r city.DistrictOverride) city.DistrictOverride { return pick(b, l, r) })
	out := city.Overrides{
		PinnedBuildings: mergeSet(base.PinnedBuildings, local.PinnedBuildings, remote.PinnedBuildings),
		HiddenFolders:   mergeSet(base.HiddenFolders, local.HiddenFolders, remote.HiddenFolders),
	}
	if len(landmarks) > 0 {
		out.Landmarks = landmarks
	}
	if len(districts) > 0 {
		out.Districts = districts
	}
	return out
}

// mergeSet keeps what either side added and drops what either side removed.
func mergeSet(base, local, remote []string) []string {
	var out []string
	for _, s := range local {
		if !slices.Contains(base, s) || slices.Contains(remote, s) {
			out = append(out, s)
		}
	}
	for _, s := range remote {
		if !slices.Contains(base, s) && !slices.Contains(local, s) {
			out = append(out, s)
		}
	}
	return out
}

// claimLots moves buildings off lots that are already taken. A pinned one stays,
// then those that stand where the server has them; the rest, which this machine
// added, moved or enlarged, find room around those.
func claimLots(d *Document, remote Document) {
	const pinned, shared, mine = 0, 1, 2
	rank := func(key string) int {
		b, r := d.Buildings[key], remote.Buildings[key]
		switch {
		case slices.Contains(d.Overrides.PinnedBuildings, b.ID):
			return pinned
		case r.DistrictID == b.DistrictID && r.Pos == b.Pos && r.Footprint == b.Footprint:
			return shared
		}
		return mine
	}
	keys := keysOf(d.Buildings)
	slices.SortStableFunc(keys, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })
	taken := make([]Building, 0, len(keys))
	for _, key := range keys {
		b, place := d.Buildings[key], rank(key)
		district, ok := d.Districts[b.DistrictID]
		if ok {
			district.SpareLots = slices.Clone(district.SpareLots)
			if place != pinned && !free(b.Pos, b.Footprint, taken) {
				b.Pos = claimLot(&district, b.Footprint, taken)
				d.Buildings[key], place = b, mine
			}
			if place != shared {
				district.SpareLots = slices.DeleteFunc(district.SpareLots, func(lot city.Bounds) bool {
					return !free(city.Pos{X: lot.X, Z: lot.Z}, city.Footprint{W: 1, D: 1}, []Building{b})
				})
			}
			d.Districts[b.DistrictID] = district
		}
		taken = append(taken, b)
	}
}

func claimLot(district *city.District, fp city.Footprint, taken []Building) city.Pos {
	for _, lot := range district.SpareLots {
		if pos := (city.Pos{X: lot.X, Z: lot.Z}); free(pos, fp, taken) {
			return pos
		}
	}
	// Past everything in the same columns, so no search is needed.
	pos := city.Pos{X: district.Bounds.X, Z: district.Bounds.Z + district.Bounds.D}
	for _, t := range taken {
		if overlap(pos.X, float64(fp.W), t.Pos.X, float64(t.Footprint.W)) {
			pos.Z = math.Max(pos.Z, t.Pos.Z+float64(t.Footprint.D)+1)
		}
	}
	district.Bounds.D = pos.Z + float64(fp.D) - district.Bounds.Z
	return pos
}

func free(pos city.Pos, fp city.Footprint, taken []Building) bool {
	return !slices.ContainsFunc(taken, func(t Building) bool {
		return overlap(pos.X, float64(fp.W), t.Pos.X, float64(t.Footprint.W)) &&
			overlap(pos.Z, float64(fp.D), t.Pos.Z, float64(t.Footprint.D))
	})
}

// overlap reports whether two spans of a line share any of it.
func overlap(a, aLen, b, bLen float64) bool { return a < b+bLen && b < a+aLen }
