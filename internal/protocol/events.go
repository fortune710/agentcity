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

// SnapshotBuilding is a reconciled building in city.snapshot.
type SnapshotBuilding struct {
	ID         string `json:"id"`
	Path       string `json:"path,omitempty"`
	DistrictID string `json:"districtId,omitempty"`
	Language   string `json:"language"`
	Tier       string `json:"tier"`
	Loc        int    `json:"loc,omitempty"`
	LotStatus  string `json:"lotStatus,omitempty"`
}

// CitySnapshot is the full city payload sent on connect and resync.
type CitySnapshot struct {
	Name      string             `json:"name,omitempty"`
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
