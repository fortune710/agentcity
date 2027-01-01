package protocol

import "encoding/json"

// Canonical WebSocket event type names.
const (
	TypeCitySnapshot    = "city.snapshot"
	TypeBuildingUpdated = "building.updated"
	TypeBuildingCreated = "building.created"
	TypeBuildingMoved   = "building.moved"
	TypeBuildingDeleted = "building.deleted"
	TypeBuildingTest    = "building.test"
	TypeAgentIntent     = "agent.intent"
	TypeAgentTesting    = "agent.testing"
	TypeAgentEdited     = "agent.edited"
	TypeAgentIdle       = "agent.idle"
	TypeDiffRequest     = "diff.request"
	TypeDiffResponse    = "diff.response"
)

// Envelope is the typed WebSocket message wrapper.
type Envelope struct {
	Type        string          `json:"type"`
	Seq         uint64          `json:"seq,omitempty"`
	SnapshotSeq uint64          `json:"snapshotSeq,omitempty"`
	Payload     json.RawMessage `json:"payload,omitempty"`
}

// SnapshotPos is a lot coordinate on the XZ plane.
type SnapshotPos struct {
	X float64 `json:"x"`
	Z float64 `json:"z"`
}

// SnapshotFootprint is a building lot size in grid units.
type SnapshotFootprint struct {
	W int `json:"w"`
	D int `json:"d"`
}

// SnapshotBounds is an axis-aligned district or spare-lot rectangle.
type SnapshotBounds struct {
	X float64 `json:"x"`
	Z float64 `json:"z"`
	W float64 `json:"w"`
	D float64 `json:"d"`
}

// SnapshotDistrict is a district footprint included in city.snapshot.
type SnapshotDistrict struct {
	ID        string           `json:"id"`
	Path      string           `json:"path,omitempty"`
	Bounds    SnapshotBounds   `json:"bounds"`
	SpareLots []SnapshotBounds `json:"spareLots,omitempty"`
}

// SnapshotGrid describes world units and road clearance.
type SnapshotGrid struct {
	Unit      float64 `json:"unit"`
	RoadWidth float64 `json:"roadWidth"`
}

// SnapshotBuilding is a reconciled building in city.snapshot.
type SnapshotBuilding struct {
	ID         string             `json:"id"`
	Path       string             `json:"path,omitempty"`
	DistrictID string             `json:"districtId,omitempty"`
	Language   string             `json:"language"`
	Tier       string             `json:"tier"`
	Loc        int                `json:"loc,omitempty"`
	LotStatus  string             `json:"lotStatus,omitempty"`
	Pos        *SnapshotPos       `json:"pos,omitempty"`
	Footprint  *SnapshotFootprint `json:"footprint,omitempty"`
}

// CitySnapshot is the full city payload sent on connect and resync.
type CitySnapshot struct {
	Name      string             `json:"name,omitempty"`
	CityID    string             `json:"cityId,omitempty"`
	Grid      *SnapshotGrid      `json:"grid,omitempty"`
	Districts []SnapshotDistrict `json:"districts,omitempty"`
	Buildings []SnapshotBuilding `json:"buildings"`
}

// BuildingUpdated is the incremental LOC/language/tier change event.
type BuildingUpdated struct {
	BuildingID   string `json:"buildingId"`
	OldLoc       int    `json:"oldLoc"`
	NewLoc       int    `json:"newLoc"`
	DeltaLoc     int    `json:"deltaLoc"`
	Language     string `json:"language"`
	Tier         string `json:"tier"`
	PreviousTier string `json:"previousTier,omitempty"`
}

// AgentEvent is the payload for agent.intent / agent.testing / agent.edited / agent.idle.
type AgentEvent struct {
	SessionID  string `json:"sessionId"`
	BuildingID string `json:"buildingId,omitempty"`
	File       string `json:"file,omitempty"`
	Agent      string `json:"agent,omitempty"`
	Tool       string `json:"tool,omitempty"`
	MoveTarget string `json:"moveTarget,omitempty"`
}

// DiffRequest asks the server for a building's live diff or file preview.
type DiffRequest struct {
	BuildingID string `json:"buildingId"`
}

// DiffResponse returns unified diff hunks and/or a file preview stub.
type DiffResponse struct {
	BuildingID string `json:"buildingId"`
	Path       string `json:"path,omitempty"`
	Preview    string `json:"preview,omitempty"`
	Diff       string `json:"diff,omitempty"`
}
