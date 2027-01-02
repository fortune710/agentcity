package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWholeCityWritesAreFewAtOnce(t *testing.T) {
	slots := &writeSlots{held: map[string]int{}}
	first, ok := slots.take("a")
	require.True(t, ok)
	_, ok = slots.take("a")
	require.True(t, ok)
	_, ok = slots.take("a")
	assert.False(t, ok, "one user does not take them all")
	for _, user := range []string{"b", "b", "c", "c"} {
		_, ok = slots.take(user)
		require.True(t, ok)
	}
	_, ok = slots.take("d")
	assert.False(t, ok, "the server only holds so many")
	first()
	_, ok = slots.take("d")
	assert.True(t, ok)
}

func TestABusyServerSaysWhenToComeBack(t *testing.T) {
	deps, _, _ := cityOf(VisibilityPrivate)
	deps.writes = &writeSlots{held: map[string]int{}, total: maxWrites}
	req := httptest.NewRequest(http.MethodPost, "/v1/cities", nil)
	req.Header.Set("Authorization", "Bearer owner-token")
	rec := httptest.NewRecorder()
	NewHandler(deps).ServeHTTP(rec, req)
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Equal(t, "2", rec.Header().Get("Retry-After"))
}

func TestOnlySoManyOperationsAreRead(t *testing.T) {
	var body struct{ Ops opList }
	require.NoError(t, json.Unmarshal([]byte(`{"ops":[{"op":"remove","path":"/a"}]}`), &body))
	assert.Len(t, body.Ops.ops, 1)
	assert.False(t, body.Ops.tooMany)
	require.Error(t, json.Unmarshal([]byte(`{"ops":{}}`), &body))
	require.Error(t, json.Unmarshal([]byte(`{"ops":[1]}`), &body))
}
