//go:build integration

package server

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheOwnerInvitesAndRemovesTeammates(t *testing.T) {
	api := newSyncAPI(t)
	doc := aDocument("core/a.go")
	id := api.create(t, doc)
	members := "/v1/cities/" + id + "/members"
	invite := func(token, username, role string) (int, map[string]any) {
		return api.send(t, http.MethodPost, members, token, map[string]string{"username": username, "role": role})
	}
	change := func(token string, files ...string) int {
		_, current := api.document(t, id)
		head, _ := api.send(t, http.MethodGet, "/v1/cities/"+id+"/head", "owner", nil)
		require.Equal(t, http.StatusOK, head)
		version, _ := api.document(t, id)
		code, _ := api.send(t, http.MethodPatch, "/v1/cities/"+id, token,
			patch(t, int(version), current, aDocument(files...)))
		return code
	}

	status, answer := invite("owner", "editor", RoleEditor)
	require.Equal(t, http.StatusOK, status, answer)
	assert.Equal(t, api.users["editor"].ID, answer["userId"])
	status, _ = invite("owner", "VIEWER", RoleViewer)
	require.Equal(t, http.StatusOK, status, "a GitHub name is the same in any case")

	assert.Equal(t, http.StatusOK, change("editor", "core/a.go", "core/b.go"))
	assert.Equal(t, http.StatusForbidden, change("viewer", "core/a.go"))
	status, _ = api.send(t, http.MethodGet, "/v1/cities/"+id, "viewer", nil)
	assert.Equal(t, http.StatusOK, status)

	status, list := api.send(t, http.MethodGet, members, "owner", nil)
	require.Equal(t, http.StatusOK, status)
	assert.ElementsMatch(t, []any{
		map[string]any{"userId": api.users["editor"].ID, "username": "editor", "role": RoleEditor},
		map[string]any{"userId": api.users["viewer"].ID, "username": "viewer", "role": RoleViewer},
	}, list["members"])

	status, _ = invite("owner", "editor", RoleViewer)
	require.Equal(t, http.StatusOK, status, "inviting again changes the role")
	assert.Equal(t, http.StatusForbidden, change("editor", "core/a.go"))

	status, _ = api.send(t, http.MethodDelete, members+"/"+api.users["editor"].ID, "owner", nil)
	require.Equal(t, http.StatusNoContent, status)
	status, _ = api.send(t, http.MethodGet, "/v1/cities/"+id, "editor", nil)
	assert.Equal(t, http.StatusForbidden, status)
	status, _ = api.send(t, http.MethodDelete, members+"/"+api.users["editor"].ID, "owner", nil)
	assert.Equal(t, http.StatusNotFound, status, "no longer a member")

	updated := api.logs.FilterMessage("members.updated").All()
	require.Len(t, updated, 4)
	first, last := updated[0].ContextMap(), updated[3].ContextMap()
	assert.Equal(t, api.users["owner"].ID, first["user_id"])
	assert.Equal(t, api.users["editor"].ID, first["member_id"])
	assert.Equal(t, RoleEditor, first["member_role"])
	assert.Equal(t, id, first["city_id"])
	assert.Equal(t, "none", last["member_role"])
}

func TestOnlyTheOwnerManagesMembers(t *testing.T) {
	api := newSyncAPI(t)
	id := share(t, api)
	members := "/v1/cities/" + id + "/members"
	for token, want := range map[string]int{"": 401, "stranger": 403, "viewer": 403, "editor": 403} {
		for _, call := range [][2]string{
			{http.MethodGet, members},
			{http.MethodPost, members},
			{http.MethodDelete, members + "/" + api.users["viewer"].ID},
		} {
			status, _ := api.send(t, call[0], call[1], token, map[string]string{"username": "stranger", "role": "editor"})
			assert.Equal(t, want, status, "%s %s as %q", call[0], call[1], token)
		}
	}
	for body, want := range map[[2]string]int{
		{"stranger", "owner"}:  http.StatusUnprocessableEntity,
		{"stranger", ""}:       http.StatusUnprocessableEntity,
		{"", RoleViewer}:       http.StatusUnprocessableEntity,
		{"nobody", RoleViewer}: http.StatusNotFound,
		{"owner", RoleViewer}:  http.StatusUnprocessableEntity,
	} {
		status, _ := api.send(t, http.MethodPost, members, "owner",
			map[string]string{"username": body[0], "role": body[1]})
		assert.Equal(t, want, status, "%v", body)
	}
}

func TestACityHasRoomForSoManyMembers(t *testing.T) {
	api := newSyncAPI(t)
	id := api.create(t, aDocument("core/a.go"))
	for i := range maxMembers {
		api.addMember(t, id, fmt.Sprint("usr_", i), RoleViewer)
	}
	status, answer := api.send(t, http.MethodPost, "/v1/cities/"+id+"/members", "owner",
		map[string]string{"username": "viewer", "role": RoleViewer})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Contains(t, fmt.Sprint(answer), "too_many_members")
}
