package citysync

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fortune710/agentcity/internal/city"
)

func patched(t *testing.T) (from, to Document) {
	t.Helper()
	from = aDocument(lot("b_1", "core/a.go", 1, 1), lot("b_2", "core/b.go", 3, 1), lot("b_3", "core/c.go", 5, 1))
	from.Overrides.Landmarks = map[string]city.LandmarkOverride{"a/b~c": {Label: "old"}}
	to = aDocument(lot("b_1", "core/a.go", 1, 1), lot("b_2", "core/b.go", 7, 1), lot("b_4", "core/d.go", 9, 1))
	grown := to.Buildings["b_1"]
	grown.Metrics.LOC = 11
	to.Buildings["b_1"] = grown
	to.Overrides.Landmarks = map[string]city.LandmarkOverride{"a/b~c": {Label: "new"}}
	to.CommitSHA = ptr("0123456789012345678901234567890123456789")
	return from, to
}

// TestGoldenPatch pins what goes over the wire: only what changed.
func TestGoldenPatch(t *testing.T) {
	from, to := patched(t)
	ops, err := Diff(from, to)
	require.NoError(t, err)
	got, err := json.MarshalIndent(ops, "", "  ")
	require.NoError(t, err)
	want, err := os.ReadFile("testdata/patch.golden.json")
	require.NoError(t, err)
	assert.JSONEq(t, string(want), string(got))

	applied, err := Apply(from, ops)
	require.NoError(t, err)
	assert.Equal(t, to, applied)
	again, err := Diff(to, to)
	require.NoError(t, err)
	assert.Empty(t, again)
	assert.Len(t, from.Buildings, 3, "applying does not change what it started from")
}

func TestApplyRefusesWhatTheClientNeverSends(t *testing.T) {
	doc := aDocument(lot("b_1", "core/a.go", 1, 1))
	for name, patch := range map[string]string{
		"move":              `[{"op":"move","from":"/name","path":"/repo"}]`,
		"copy":              `[{"op":"copy","from":"/name","path":"/repo"}]`,
		"whole document":    `[{"op":"replace","path":"","value":{}}]`,
		"not a pointer":     `[{"op":"add","path":"name","value":"x"}]`,
		"no value":          `[{"op":"add","path":"/name"}]`,
		"absent member":     `[{"op":"remove","path":"/buildings/b_9"}]`,
		"replace absent":    `[{"op":"replace","path":"/buildings/b_9","value":{}}]`,
		"absent parent":     `[{"op":"add","path":"/buildings/b_9/pos","value":{}}]`,
		"through a string":  `[{"op":"add","path":"/name/first","value":"x"}]`,
		"unknown field":     `[{"op":"add","path":"/buildings/b_1/content","value":"package main"}]`,
		"unknown top level": `[{"op":"add","path":"/state","value":{}}]`,
		"wrong type":        `[{"op":"replace","path":"/name","value":7}]`,
		"bad value":         `[{"op":"replace","path":"/name","value":"x"}, {"op":"add","path":"/buildings","value":3}]`,
	} {
		var ops []Op
		require.NoError(t, json.Unmarshal([]byte(patch), &ops), name)
		_, err := Apply(doc, ops)
		require.ErrorIs(t, err, ErrBadPatch, name)
		assert.NotContains(t, err.Error(), "package main", name)
	}
	_, err := Apply(doc, []Op{{Op: "remove", Path: "/buildings/b_9"}})
	require.ErrorIs(t, err, ErrStalePatch, "the server uses this to tell a late writer from a broken one")
	_, err = Apply(doc, []Op{{Op: "move", Path: "/name"}})
	require.NotErrorIs(t, err, ErrStalePatch)
	_, err = Apply(doc, []Op{{Op: "add", Path: "/name/first", Value: json.RawMessage(`"x"`)}})
	require.NotErrorIs(t, err, ErrStalePatch, "reading the city again cannot make this path work")
	// null is a value, and a commit can go away.
	var ops []Op
	require.NoError(t, json.Unmarshal([]byte(`[{"op":"replace","path":"/commitSha","value":null}]`), &ops))
	doc.CommitSHA = ptr("0123456789012345678901234567890123456789")
	got, err := Apply(doc, ops)
	require.NoError(t, err)
	assert.Nil(t, got.CommitSHA)
}

func FuzzApplyJSONPatch(f *testing.F) {
	f.Add(`[{"op":"replace","path":"/name","value":"x"}]`)
	f.Add(`[{"op":"add","path":"/buildings/b_2","value":{"id":"b_2"}}]`)
	f.Add(`[{"op":"remove","path":"/buildings/b_1/metrics/loc"},{"op":"add","path":"/~1~0","value":null}]`)
	f.Add(`[{"op":"remove","path":"/"}]`)
	doc := aDocument(lot("b_1", "core/a.go", 1, 1))
	before, err := json.Marshal(doc)
	require.NoError(f, err)
	f.Fuzz(func(t *testing.T, patch string) {
		var ops []Op
		if json.Unmarshal([]byte(patch), &ops) != nil {
			return
		}
		got, err := Apply(doc, ops)
		after, _ := json.Marshal(doc)
		require.Equal(t, string(before), string(after))
		if err != nil {
			require.ErrorIs(t, err, ErrBadPatch)
			return
		}
		_ = got.Validate() // must not panic on anything a patch can make
		_, err = Diff(doc, got)
		require.NoError(t, err)
	})
}
