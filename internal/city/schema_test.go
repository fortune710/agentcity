package city

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateCityJSON_ValidWithAndWithoutCityID(t *testing.T) {
	cases := []struct {
		name    string
		payload string
	}{
		{
			name: "with cityId",
			payload: `{
  "$schema": "https://agentcity.dev/schemas/city.v1.schema.json",
  "version": 1,
  "cityId": "cty_01jgz8x9q2w4m6n8p0r2s4t6",
  "name": "demo",
  "grid": {"unit": 1, "roadWidth": 2},
  "districts": [{"id": "dst_src", "path": "src", "bounds": {"x": 0, "z": 0, "w": 10, "d": 10}}],
  "buildings": [{
    "id": "b_abc123",
    "path": "src/main.go",
    "districtId": "dst_src",
    "pos": {"x": 1, "z": 1},
    "footprint": {"w": 2, "d": 2},
    "lotStatus": "occupied"
  }]
}`,
		},
		{
			name: "without cityId",
			payload: `{
  "version": 1,
  "name": "local",
  "grid": {"unit": 1, "roadWidth": 2},
  "districts": [],
  "buildings": []
}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, err := ParseCityJSON([]byte(tc.payload))
			require.NoError(t, err)
			require.NoError(t, Validate(c))
			assert.Equal(t, 1, c.Version)
		})
	}
}

func TestValidateCityJSON_RejectsForbiddenFields(t *testing.T) {
	forbidden := []string{
		`{"version":1,"name":"x","grid":{"unit":1,"roadWidth":2},"districts":[],"buildings":[],"height":10}`,
		`{"version":1,"name":"x","grid":{"unit":1,"roadWidth":2},"districts":[],"buildings":[],"testStatus":"pass"}`,
		`{"version":1,"name":"x","grid":{"unit":1,"roadWidth":2},"districts":[],"buildings":[],"weather":"rain"}`,
	}
	for _, payload := range forbidden {
		_, err := ParseCityJSON([]byte(payload))
		require.Error(t, err, "expected rejection for %s", payload)
	}
}

func TestCityIDRoundTrip(t *testing.T) {
	c := &City{
		Version: 1,
		CityID:  "cty_01abc",
		Name:    "roundtrip",
		Grid:    Grid{Unit: 1, RoadWidth: 2},
	}
	data, err := json.Marshal(c)
	require.NoError(t, err)
	parsed, err := ParseCityJSON(data)
	require.NoError(t, err)
	assert.Equal(t, "cty_01abc", parsed.CityID)
}
