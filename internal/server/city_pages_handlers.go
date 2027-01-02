package server

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
	citysync "github.com/fortune710/agentcity/internal/sync"
)

// buildingsPerPage is how many buildings a page holds unless asked otherwise,
// and the most it can be asked to hold is allBuildings.
const buildingsPerPage = 2000

// Sharing changes who can see a city.
type Sharing interface {
	SetVisibility(ctx context.Context, cityID, visibility string) error
}

// roleOf is what u is to c: "owner", "editor", "viewer" or nothing.
func roleOf(c *City, u *User) string {
	if u == nil || u.ID == "" {
		return ""
	}
	if u.ID == c.OwnerID {
		return roleOwner
	}
	role := ""
	for _, m := range c.Members {
		if m.UserID == u.ID && (m.Role == RoleEditor || m.Role == RoleViewer) {
			role = m.Role
		}
	}
	return role
}

// buildingPage sends a city's buildings a page at a time, in the order of their
// keys. A client whose pages name different versions starts again.
func buildingPage(d Deps) cityHandler {
	return func(w http.ResponseWriter, r *http.Request, c *City, _ *User) {
		limit := buildingsPerPage
		if value := r.URL.Query().Get("limit"); value != "" {
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > allBuildings {
				writeError(w, http.StatusBadRequest, "bad_request", "limit must be from 1 to "+strconv.Itoa(allBuildings))
				return
			}
			limit = n
		}
		docs, err := d.Sync.Buildings(r.Context(), c.ID, c.Rev, r.URL.Query().Get("after"), limit)
		if err != nil {
			serverError(w, r, err)
			return
		}
		buildings := make(map[string]citysync.Building, len(docs))
		next := ""
		for _, b := range docs {
			buildings[b.BuildingID] = citysync.Building{Building: b.Building, Metrics: citysync.Metrics(b.Metrics)}
		}
		if len(docs) == limit {
			next = docs[len(docs)-1].BuildingID
		}
		writeCompressed(w, r, map[string]any{"version": c.Version, "buildings": buildings, "next": next})
	}
}

// setVisibility makes a city public or private again. Only its owner may.
func setVisibility(d Deps) cityHandler {
	return func(w http.ResponseWriter, r *http.Request, c *City, u *User) {
		start := time.Now()
		var body struct {
			Visibility string `json:"visibility"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		if body.Visibility != VisibilityPrivate && body.Visibility != VisibilityPublic {
			writeError(w, http.StatusUnprocessableEntity, "invalid_visibility", `visibility is "private" or "public"`)
			return
		}
		if err := d.Sharing.SetVisibility(r.Context(), c.ID, body.Visibility); err != nil {
			serverError(w, r, err)
			return
		}
		logging.FromContext(r.Context()).Info("city_page.visibility_updated",
			zap.String("event", "city_page.visibility_updated"), zap.String("user_id", u.ID),
			zap.String("visibility", body.Visibility), zap.Int64("duration_ms", time.Since(start).Milliseconds()))
		writeJSON(w, http.StatusOK, map[string]string{"visibility": body.Visibility})
	}
}
