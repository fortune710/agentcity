package citysync

import (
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
// seen, unless a manual pin says otherwise.
func Merge(base, local, remote Document) Document {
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
	out.Buildings = mergeMap(base.Buildings, local.Buildings, remote.Buildings, func(b, l, r Building) Building {
		m := l
		m.Path = pick(b.Path, l.Path, r.Path)
		m.PreviousPath = pick(b.PreviousPath, l.PreviousPath, r.PreviousPath)
		m.LotStatus = pick(b.LotStatus, l.LotStatus, r.LotStatus)
		m.Footprint = pick(b.Footprint, l.Footprint, r.Footprint)
		m.Metrics = pick(b.Metrics, l.Metrics, r.Metrics)
		var from Building
		switch {
		case slices.Contains(local.Overrides.PinnedBuildings, l.ID):
			from = l
		case slices.Contains(remote.Overrides.PinnedBuildings, r.ID):
			from = r
		default:
			from = pick(placement(b), placement(r), placement(l))
		}
		m.DistrictID, m.Pos = from.DistrictID, from.Pos
		return m
	})
	claimLots(&out, base, local, remote)
	return out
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

// claimLots moves each building that only this machine has off any lot already
// taken, onto a spare lot of its district or a new row below it.
func claimLots(d *Document, base, local, remote Document) {
	var added []string
	taken := make([]Building, 0, len(d.Buildings))
	for key, b := range d.Buildings {
		_, inBase := base.Buildings[key]
		_, inRemote := remote.Buildings[key]
		_, inLocal := local.Buildings[key]
		if inLocal && !inBase && !inRemote && !slices.Contains(d.Overrides.PinnedBuildings, b.ID) {
			added = append(added, key)
		} else {
			taken = append(taken, b)
		}
	}
	slices.Sort(added)
	for _, key := range added {
		b := d.Buildings[key]
		if district, ok := d.Districts[b.DistrictID]; ok {
			district.SpareLots = slices.Clone(district.SpareLots)
			if !free(b.Pos, b.Footprint, taken) {
				b.Pos = claimLot(&district, b.Footprint, taken)
				d.Buildings[key] = b
			}
			district.SpareLots = slices.DeleteFunc(district.SpareLots, func(lot city.Bounds) bool {
				return !free(city.Pos{X: lot.X, Z: lot.Z}, city.Footprint{W: 1, D: 1}, []Building{b})
			})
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
