package layout

import (
	"math"
	"path"
	"slices"
	"sort"
	"strings"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/city"
	"github.com/fortune710/agentcity/internal/logging"
	"github.com/fortune710/agentcity/internal/metrics"
)

// FileSpec is a scanned file ready for layout.
type FileSpec struct {
	Path      string
	Hash      string
	Footprint metrics.Footprint
}

// PackOptions configures spare-lot reserve.
type PackOptions struct {
	SpareRatio float64
	RoadWidth  float64
}

// Pack places buildings deterministically, preserving existing IDs/positions.
func Pack(prev *city.City, files []FileSpec, opts PackOptions) (*city.City, error) {
	if opts.SpareRatio <= 0 {
		opts.SpareRatio = 0.25
	}
	if opts.RoadWidth <= 0 {
		opts.RoadWidth = 2
	}

	out := &city.City{
		Schema:    "https://agentcity.dev/schemas/city.v1.schema.json",
		Version:   1,
		Name:      "city",
		Grid:      city.Grid{Unit: 1, RoadWidth: opts.RoadWidth},
		Districts: nil,
		Buildings: nil,
		Overrides: city.Overrides{},
	}
	if prev != nil {
		out.Name = prev.Name
		out.CityID = prev.CityID
		out.Overrides = prev.Overrides
		out.Grid = prev.Grid
	}

	pinned := map[string]bool{}
	for _, id := range out.Overrides.PinnedBuildings {
		pinned[id] = true
	}

	mem := takeMemory(prev)
	resultBuildings := []city.Building{}
	districtFiles := map[string][]FileSpec{}

	for _, f := range files {
		dir := path.Dir(f.Path)
		if dir == "." {
			dir = "root"
		}
		districtFiles[dir] = append(districtFiles[dir], f)
	}
	// A district keeps its place for its lots, even once it has no files.
	if prev != nil {
		used := districtsInUse(prev.Buildings)
		for _, d := range prev.Districts {
			if _, ok := districtFiles[d.Path]; !ok && used[d.ID] {
				districtFiles[d.Path] = nil
			}
		}
	}
	dirs := make([]string, 0, len(districtFiles))
	for d := range districtFiles {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)

	want := map[string]city.Bounds{}
	sorted := make([]FileSpec, 0, len(files))
	for _, dir := range dirs {
		dfiles := districtFiles[dir]
		sort.Slice(dfiles, func(i, j int) bool { return dfiles[i].Path < dfiles[j].Path })
		sorted = append(sorted, dfiles...)
		want[dir] = districtSize(dfiles, opts.RoadWidth)
	}

	// Reserve the lots that are already built on before handing out any.
	occ := city.NewOccupancy()
	continued := continuations(prev, sorted, mem)
	bounds := districtBounds(prev, dirs, want, opts.RoadWidth)
	rightEdge := map[string]float64{}
	for dir, b := range bounds {
		rightEdge[city.NewDistrictID(dir)] = b.X + b.W
	}
	seats, emptyLots := seatPrevious(occ, prev, sorted, continued, pinned, rightEdge)

	takenIDs := map[string]bool{}
	if prev != nil {
		for _, b := range prev.Buildings {
			takenIDs[b.ID] = true
		}
	}
	issuedIDs := map[string]bool{}
	claimed := map[int]bool{} // indexes in prev.Buildings

	for _, dir := range dirs {
		dist := city.District{ID: city.NewDistrictID(dir), Path: dir, Bounds: bounds[dir]}
		out.Districts = append(out.Districts, dist)

		place := func(fp city.Footprint) city.Pos {
			pos := occ.Spot(dist.Bounds, fp)
			occ.Take(city.Area(pos, fp))
			return pos
		}

		for _, f := range districtFiles[dir] {
			fp := city.Footprint{W: f.Footprint.W, D: f.Footprint.D}
			seed := f.Path + "|" + f.Hash
			p := f.Path
			var b city.Building
			if i, ok := continued[f.Path]; ok {
				claimed[i] = true
				b = prev.Buildings[i]
				s, seated := seats[i]
				if seated && s.stays {
					b.Footprint = s.footprint
				} else {
					if seated { // cross-folder move: leave an empty lot behind
						emptyLots = append(emptyLots, vacate(b, s.footprint))
					}
					b.DistrictID = dist.ID
					b.Pos = place(fp)
					b.Footprint = fp
				}
				if issuedIDs[b.ID] {
					b.ID = freshID(seed, takenIDs)
				}
			} else {
				b = city.Building{
					ID:         freshID(seed, takenIDs),
					DistrictID: dist.ID,
					Pos:        place(fp),
					Footprint:  fp,
				}
			}
			b.Path = &p
			b.LotStatus = "occupied"
			issuedIDs[b.ID] = true
			mem[f.Path] = f.Hash
			mem[b.ID] = f.Hash
			resultBuildings = append(resultBuildings, b)
		}
	}

	// Mark deleted (unclaimed previous occupied) as empty
	if prev != nil {
		for i, b := range prev.Buildings {
			if b.LotStatus != "occupied" || claimed[i] || pinned[b.ID] {
				continue
			}
			if s, seated := seats[i]; seated {
				emptyLots = append(emptyLots, vacate(b, s.footprint))
			}
		}
	}
	// Empty lots go last: lookups by ID take the first match, and a moved
	// building shares its ID with the lot it left.
	resultBuildings = append(resultBuildings, emptyLots...)

	// Cover every building and lot, then offer only ground nothing is on.
	used := districtsInUse(resultBuildings)
	out.Districts = slices.DeleteFunc(out.Districts, func(d city.District) bool {
		return len(districtFiles[d.Path]) == 0 && !used[d.ID]
	})
	pad := math.Max(1.5, opts.RoadWidth)
	for i := range out.Districts {
		d := &out.Districts[i]
		for _, b := range resultBuildings {
			if b.DistrictID == d.ID {
				d.Bounds.D = math.Max(d.Bounds.D, b.Pos.Z+float64(b.Footprint.D)+pad-d.Bounds.Z)
			}
		}
		spares := int(float64(len(districtFiles[d.Path]))*opts.SpareRatio) + 2
		d.SpareLots = occ.SpareLots(d.Bounds, spares)
	}

	out.Buildings = resultBuildings
	storeMemory(out, mem)
	logging.L().Info("layout.built",
		zap.String("event", "layout.built"),
		zap.String("city_id", out.CityID),
		zap.Int("building_count", len(out.Buildings)),
	)
	return out, nil
}

func sameDir(a, b string) bool {
	return path.Dir(a) == path.Dir(b)
}

// districtSize is the block a district needs for its files, with wider cells
// when footprints are too big for the usual ones.
func districtSize(files []FileSpec, roadWidth float64) city.Bounds {
	size := denseDistrictBounds(0, len(files), roadWidth)
	side := 0
	for _, f := range files {
		side = max(side, f.Footprint.W)
	}
	if cell := float64(side + 1); cell > districtCell && len(files) > 1 {
		size.W += float64(districtColumns(len(files))) * (cell - districtCell)
	}
	return size
}

// districtCell is the room one building is given when sizing a district.
const districtCell = 3.0

func districtColumns(buildingCount int) int {
	return max(2, int(math.Ceil(math.Sqrt(float64(buildingCount)))))
}

// denseDistrictBounds sizes a district so its footprint tracks building count
// instead of a fixed 24×20 empty block.
func denseDistrictBounds(index, buildingCount int, roadWidth float64) city.Bounds {
	if buildingCount < 1 {
		buildingCount = 1
	}
	cols := districtColumns(buildingCount)
	rows := int(math.Ceil(float64(buildingCount) / float64(cols)))
	if rows < 1 {
		rows = 1
	}
	pad := math.Max(1.5, roadWidth)
	w := float64(cols)*districtCell + pad*2
	d := float64(rows)*districtCell + pad*2
	gap := w + math.Max(2.5, roadWidth+1)
	return city.Bounds{X: float64(index) * gap, Z: 0, W: w, D: d}
}

// memory is stored in a package map keyed by city pointer identity — for tests we use Name|CityID key.
var memoryStore = map[string]map[string]string{}

func memoryKey(c *city.City) string {
	if c == nil {
		return ""
	}
	return c.Name + "|" + c.CityID
}

func takeMemory(prev *city.City) map[string]string {
	if prev == nil {
		return map[string]string{}
	}
	if m, ok := memoryStore[memoryKey(prev)]; ok {
		cp := map[string]string{}
		for k, v := range m {
			cp[k] = v
		}
		return cp
	}
	return map[string]string{}
}

func storeMemory(c *city.City, mem map[string]string) {
	memoryStore[memoryKey(c)] = mem
	_ = strings.Builder{}
}
