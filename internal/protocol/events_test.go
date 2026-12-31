package protocol

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCitySnapshotRoundTripIncludesLanguageTierAndSeq(t *testing.T) {
	env := Envelope{
		Type:        TypeCitySnapshot,
		Seq:         7,
		SnapshotSeq: 7,
		Payload: mustJSON(t, CitySnapshot{
			Name: "demo",
			Buildings: []SnapshotBuilding{
				{
					ID:         "b_abc",
					Path:       "internal/protocol/events.go",
					DistrictID: "dst_internal",
					Language:   "go",
					Tier:       "house",
					Loc:        42,
					LotStatus:  "occupied",
				},
			},
		}),
	}

	raw, err := json.Marshal(env)
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	assert.Equal(t, TypeCitySnapshot, decoded["type"])
	assert.Equal(t, float64(7), decoded["seq"])
	assert.Equal(t, float64(7), decoded["snapshotSeq"])

	payload, ok := decoded["payload"].(map[string]any)
	require.True(t, ok)
	buildings, ok := payload["buildings"].([]any)
	require.True(t, ok)
	require.Len(t, buildings, 1)
	b, ok := buildings[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "go", b["language"])
	assert.Equal(t, "house", b["tier"])
	_, hasColor := b["color"]
	assert.False(t, hasColor, "snapshot buildings must send language IDs, not raw color")

	var round Envelope
	require.NoError(t, json.Unmarshal(raw, &round))
	assert.Equal(t, env.Type, round.Type)
	assert.Equal(t, env.Seq, round.Seq)
	assert.Equal(t, env.SnapshotSeq, round.SnapshotSeq)

	var snap CitySnapshot
	require.NoError(t, json.Unmarshal(round.Payload, &snap))
	require.Len(t, snap.Buildings, 1)
	assert.Equal(t, "go", snap.Buildings[0].Language)
	assert.Equal(t, "house", snap.Buildings[0].Tier)
}

func TestCitySnapshotRoundTripIncludesLayoutGeometry(t *testing.T) {
	snap := CitySnapshot{
		Name:   "demo",
		CityID: "cty_demo",
		Grid:   &SnapshotGrid{Unit: 1, RoadWidth: 2},
		Districts: []SnapshotDistrict{
			{ID: "dst_core", Path: "core", Bounds: SnapshotBounds{X: 0, Z: 0, W: 24, D: 18}},
		},
		Buildings: []SnapshotBuilding{
			{
				ID:        "b_abc",
				Language:  "go",
				Tier:      "house",
				Pos:       &SnapshotPos{X: 2, Z: 4},
				Footprint: &SnapshotFootprint{W: 2, D: 3},
			},
		},
	}
	raw, err := json.Marshal(snap)
	require.NoError(t, err)
	var decoded CitySnapshot
	require.NoError(t, json.Unmarshal(raw, &decoded))
	assert.Equal(t, "cty_demo", decoded.CityID)
	require.NotNil(t, decoded.Grid)
	assert.Equal(t, 2.0, decoded.Grid.RoadWidth)
	require.Len(t, decoded.Districts, 1)
	require.NotNil(t, decoded.Buildings[0].Pos)
	assert.Equal(t, 2.0, decoded.Buildings[0].Pos.X)
	require.NotNil(t, decoded.Buildings[0].Footprint)
	assert.Equal(t, 3, decoded.Buildings[0].Footprint.D)
}

func TestBuildingUpdatedRoundTripIncludesLanguageAndTier(t *testing.T) {
	env := Envelope{
		Type: TypeBuildingUpdated,
		Seq:  8,
		Payload: mustJSON(t, BuildingUpdated{
			BuildingID:   "b_abc",
			OldLoc:       40,
			NewLoc:       180,
			DeltaLoc:     140,
			Language:     "ts",
			Tier:         "midrise",
			PreviousTier: "house",
		}),
	}

	raw, err := json.Marshal(env)
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	assert.Equal(t, float64(8), decoded["seq"])
	_, hasSnapshotSeq := decoded["snapshotSeq"]
	assert.False(t, hasSnapshotSeq)

	payload := decoded["payload"].(map[string]any)
	assert.Equal(t, "ts", payload["language"])
	assert.Equal(t, "midrise", payload["tier"])
	assert.Equal(t, "house", payload["previousTier"])
	_, hasColor := payload["color"]
	assert.False(t, hasColor)

	var round Envelope
	require.NoError(t, json.Unmarshal(raw, &round))
	var upd BuildingUpdated
	require.NoError(t, json.Unmarshal(round.Payload, &upd))
	assert.Equal(t, "ts", upd.Language)
	assert.Equal(t, "midrise", upd.Tier)
	assert.Equal(t, "house", upd.PreviousTier)
}

func TestDiffRequestAndResponseRoundTrip(t *testing.T) {
	req := Envelope{
		Type:    TypeDiffRequest,
		Payload: mustJSON(t, DiffRequest{BuildingID: "b_abc"}),
	}
	raw, err := json.Marshal(req)
	require.NoError(t, err)

	var decoded Envelope
	require.NoError(t, json.Unmarshal(raw, &decoded))
	assert.Equal(t, TypeDiffRequest, decoded.Type)
	assert.Equal(t, uint64(0), decoded.Seq)

	var payload DiffRequest
	require.NoError(t, json.Unmarshal(decoded.Payload, &payload))
	assert.Equal(t, "b_abc", payload.BuildingID)

	resp := Envelope{
		Type: TypeDiffResponse,
		Seq:  9,
		Payload: mustJSON(t, DiffResponse{
			BuildingID: "b_abc",
			Path:       "main.go",
			Preview:    "package main\n",
		}),
	}
	raw, err = json.Marshal(resp)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &decoded))
	assert.Equal(t, TypeDiffResponse, decoded.Type)
	assert.Equal(t, uint64(9), decoded.Seq)

	var diff DiffResponse
	require.NoError(t, json.Unmarshal(decoded.Payload, &diff))
	assert.Equal(t, "main.go", diff.Path)
	assert.Equal(t, "package main\n", diff.Preview)
}

func TestCanonicalEventTypeConstants(t *testing.T) {
	assert.Equal(t, "city.snapshot", TypeCitySnapshot)
	assert.Equal(t, "building.updated", TypeBuildingUpdated)
	assert.Equal(t, "building.created", TypeBuildingCreated)
	assert.Equal(t, "building.moved", TypeBuildingMoved)
	assert.Equal(t, "building.deleted", TypeBuildingDeleted)
	assert.Equal(t, "building.test", TypeBuildingTest)
	assert.Equal(t, "agent.intent", TypeAgentIntent)
	assert.Equal(t, "agent.testing", TypeAgentTesting)
	assert.Equal(t, "agent.edited", TypeAgentEdited)
	assert.Equal(t, "agent.idle", TypeAgentIdle)
	assert.Equal(t, "diff.request", TypeDiffRequest)
	assert.Equal(t, "diff.response", TypeDiffResponse)
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return raw
}
