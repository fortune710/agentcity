//go:build integration

package server

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// share creates a city of five files with an editor and a viewer.
func share(t *testing.T, api *syncAPI) string {
	t.Helper()
	id := api.create(t, aDocument("core/secret-plan.go", "b.go", "c.go", "d.go", "e.go"))
	for user, role := range map[string]string{"editor": RoleEditor, "viewer": RoleViewer} {
		api.addMember(t, id, api.users[user].ID, role)
	}
	return id
}

func TestWhoMaySeeACityPage(t *testing.T) {
	api := newSyncAPI(t)
	id := share(t, api)
	status := func(path, token string) int {
		code, answer := api.send(t, http.MethodGet, path, token, nil)
		if code != http.StatusOK {
			text := fmt.Sprint(answer)
			assert.NotContains(t, text, "shop", "a refusal names nothing")
			assert.NotContains(t, text, "secret-plan")
		}
		return code
	}
	for _, path := range []string{"/v1/cities/" + id, "/v1/cities/" + id + "/buildings"} {
		for token, want := range map[string]int{"": 401, "stranger": 403, "viewer": 200, "editor": 200, "owner": 200} {
			assert.Equal(t, want, status(path, token), "%s as %q", path, token)
		}
	}

	visibility := "/v1/cities/" + id + "/visibility"
	for token, want := range map[string]int{"": 401, "stranger": 403, "viewer": 403, "editor": 403} {
		code, _ := api.send(t, http.MethodPatch, visibility, token, map[string]string{"visibility": "public"})
		assert.Equal(t, want, code, "%q", token)
	}
	code, _ := api.send(t, http.MethodPatch, visibility, "owner", map[string]string{"visibility": "everyone"})
	assert.Equal(t, http.StatusUnprocessableEntity, code)
	code, answer := api.send(t, http.MethodPatch, visibility, "owner", map[string]string{"visibility": "public"})
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, "public", answer["visibility"])
	for _, token := range []string{"", "stranger"} {
		assert.Equal(t, http.StatusOK, status("/v1/cities/"+id, token))
		assert.Equal(t, http.StatusOK, status("/v1/cities/"+id+"/buildings", token))
	}
	code, _ = api.send(t, http.MethodPatch, visibility, "", map[string]string{"visibility": "private"})
	assert.Equal(t, http.StatusUnauthorized, code, "public is not writable")

	updated := api.logs.FilterMessage("city_page.visibility_updated").All()
	require.Len(t, updated, 1)
	fields := updated[0].ContextMap()
	assert.Equal(t, "public", fields["visibility"])
	assert.Equal(t, id, fields["city_id"])
	assert.Equal(t, api.users["owner"].ID, fields["user_id"])
}

func TestACityPageIsReadInPages(t *testing.T) {
	api := newSyncAPI(t)
	id := share(t, api)

	code, city := api.send(t, http.MethodGet, "/v1/cities/"+id+"?buildings=none", "viewer", nil)
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, "shop", city["name"])
	assert.Equal(t, "viewer", city["role"])
	assert.Equal(t, VerificationSelfReported, city["verification"])
	assert.EqualValues(t, 5, city["lots"])
	document := city["document"].(map[string]any)
	assert.Nil(t, document["buildings"])
	assert.NotEmpty(t, document["districts"])
	fetched := api.logs.FilterMessage("city_page.fetched").All()
	require.Len(t, fetched, 1)
	assert.Equal(t, "private", fetched[0].ContextMap()["visibility"])
	assert.Equal(t, api.users["viewer"].ID, fetched[0].ContextMap()["user_id"])

	seen, after := map[string]bool{}, ""
	for page := 0; ; page++ {
		code, answer := api.send(t, http.MethodGet, "/v1/cities/"+id+"/buildings?limit=2&after="+after, "owner", nil)
		require.Equal(t, http.StatusOK, code)
		assert.EqualValues(t, 1, answer["version"])
		for key := range answer["buildings"].(map[string]any) {
			assert.False(t, seen[key], "%s came twice", key)
			seen[key] = true
		}
		if after, _ = answer["next"].(string); after == "" {
			assert.Equal(t, 2, page)
			break
		}
	}
	assert.Len(t, seen, 5)

	for _, bad := range []string{"limit=0", "limit=5001", "limit=all"} {
		code, _ := api.send(t, http.MethodGet, "/v1/cities/"+id+"/buildings?"+bad, "owner", nil)
		assert.Equal(t, http.StatusBadRequest, code, bad)
	}
}

// addMember invites a user, as the members API will.
func (a *syncAPI) addMember(t *testing.T, cityID, userID, role string) {
	t.Helper()
	_, err := a.store.db.Collection(citiesCollection).UpdateByID(context.Background(), cityID,
		bson.M{"$push": bson.M{"members": Member{UserID: userID, Role: role}}})
	require.NoError(t, err)
}
