package city

// City is the committed .agentcity/city.json document.
// Height, test status, and weather are NEVER stored here.
type City struct {
	Schema    string     `json:"$schema,omitempty"`
	Version   int        `json:"version"`
	CityID    string     `json:"cityId,omitempty"`
	Name      string     `json:"name"`
	Grid      Grid       `json:"grid"`
	Districts []District `json:"districts"`
	Buildings []Building `json:"buildings"`
	Overrides Overrides  `json:"overrides,omitempty"`
}

// Grid describes world units and road clearance.
type Grid struct {
	Unit      float64 `json:"unit"`
	RoadWidth float64 `json:"roadWidth"`
}

// Bounds is an axis-aligned rectangle on the XZ plane.
type Bounds struct {
	X float64 `json:"x"`
	Z float64 `json:"z"`
	W float64 `json:"w"`
	D float64 `json:"d"`
}

// Pos is a lot coordinate.
type Pos struct {
	X float64 `json:"x"`
	Z float64 `json:"z"`
}

// Footprint is clamped to 1..6 grid units.
type Footprint struct {
	W int `json:"w"`
	D int `json:"d"`
}

// District groups buildings under a folder path.
type District struct {
	ID        string   `json:"id"`
	Path      string   `json:"path"`
	Bounds    Bounds   `json:"bounds"`
	SpareLots []Bounds `json:"spareLots,omitempty"`
}

// Cover grows the district's bounds to hold a lot. They never shrink here.
func (d *District) Cover(pos Pos, fp Footprint) {
	at := &d.Bounds
	if pos.X < at.X {
		at.W, at.X = at.W+at.X-pos.X, pos.X
	}
	if pos.Z < at.Z {
		at.D, at.Z = at.D+at.Z-pos.Z, pos.Z
	}
	at.W = max(at.W, pos.X+float64(fp.W)-at.X)
	at.D = max(at.D, pos.Z+float64(fp.D)-at.Z)
}

// Building is a rename-stable lot assignment for one code/text file.
type Building struct {
	ID           string    `json:"id"`
	Path         *string   `json:"path"`
	PreviousPath string    `json:"previousPath,omitempty"`
	DistrictID   string    `json:"districtId"`
	Pos          Pos       `json:"pos"`
	Footprint    Footprint `json:"footprint"`
	LotStatus    string    `json:"lotStatus"`
}

// Overrides always win over computed defaults.
type Overrides struct {
	PinnedBuildings []string                    `json:"pinnedBuildings,omitempty" yaml:"pinnedBuildings,omitempty"`
	Landmarks       map[string]LandmarkOverride `json:"landmarks,omitempty" yaml:"landmarks,omitempty"`
	Districts       map[string]DistrictOverride `json:"districts,omitempty" yaml:"districts,omitempty"`
	HiddenFolders   []string                    `json:"hiddenFolders,omitempty" yaml:"hiddenFolders,omitempty"`
}

// LandmarkOverride is a pinned monument style.
type LandmarkOverride struct {
	Label string `json:"label,omitempty" yaml:"label,omitempty"`
	Style string `json:"style,omitempty" yaml:"style,omitempty"`
}

// DistrictOverride customizes district display.
type DistrictOverride struct {
	DisplayName string `json:"displayName,omitempty" yaml:"displayName,omitempty"`
	AccentColor string `json:"accentColor,omitempty" yaml:"accentColor,omitempty"`
}
