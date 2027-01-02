package server

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"time"

	"go.uber.org/zap"

	"github.com/fortune710/agentcity/internal/logging"
)

// maxMembers is far more than a team that shares one city.
const maxMembers = 100

// errTooManyMembers means a city has no room for another.
var errTooManyMembers = errors.New("the city has too many members")

// usernamePattern is what GitHub allows a login to be.
var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)

// Members keeps who a city's owner has invited.
type Members interface {
	UserByUsername(ctx context.Context, username string) (*User, error)
	Usernames(ctx context.Context, userIDs []string) (map[string]string, error)
	SetMember(ctx context.Context, cityID string, m Member) error
	RemoveMember(ctx context.Context, cityID, userID string) error
}

func listMembers(d Deps) cityHandler {
	return func(w http.ResponseWriter, r *http.Request, c *City, _ *User) {
		ids := make([]string, 0, len(c.Members))
		for _, m := range c.Members {
			ids = append(ids, m.UserID)
		}
		names, err := d.Members.Usernames(r.Context(), ids)
		if err != nil {
			serverError(w, r, err)
			return
		}
		members := make([]memberAnswer, 0, len(c.Members))
		for _, m := range c.Members {
			members = append(members, memberAnswer{UserID: m.UserID, Username: names[m.UserID], Role: m.Role})
		}
		writeJSON(w, http.StatusOK, map[string]any{"members": members})
	}
}

type memberAnswer struct {
	UserID   string `json:"userId"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

// inviteMember gives someone who has signed in here a role in the city, or
// changes the role they have.
func inviteMember(d Deps) cityHandler {
	return func(w http.ResponseWriter, r *http.Request, c *City, u *User) {
		start := time.Now()
		var body struct {
			Username string `json:"username"`
			Role     string `json:"role"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		if body.Role != RoleEditor && body.Role != RoleViewer {
			writeError(w, http.StatusUnprocessableEntity, "invalid_member", `role is "editor" or "viewer"`)
			return
		}
		if !usernamePattern.MatchString(body.Username) {
			writeError(w, http.StatusUnprocessableEntity, "invalid_member", "username is a GitHub login")
			return
		}
		invited, err := d.Members.UserByUsername(r.Context(), body.Username)
		switch {
		case errors.Is(err, ErrNotFound):
			writeError(w, http.StatusNotFound, "user_not_found",
				"nobody of that name has signed in here yet; ask them to run agentcity login")
			return
		case err != nil:
			serverError(w, r, err)
			return
		case invited.ID == c.OwnerID:
			writeError(w, http.StatusUnprocessableEntity, "invalid_member", "the owner needs no invitation")
			return
		}
		err = d.Members.SetMember(r.Context(), c.ID, Member{UserID: invited.ID, Role: body.Role})
		switch {
		case errors.Is(err, errTooManyMembers):
			writeError(w, http.StatusUnprocessableEntity, "too_many_members", "the city has no room for more members")
			return
		case err != nil:
			serverError(w, r, err)
			return
		}
		logMember(r.Context(), u, invited.ID, body.Role, start)
		writeJSON(w, http.StatusOK, memberAnswer{UserID: invited.ID, Username: invited.Username, Role: body.Role})
	}
}

func removeMember(d Deps) cityHandler {
	return func(w http.ResponseWriter, r *http.Request, c *City, u *User) {
		start := time.Now()
		id := r.PathValue("userId")
		err := d.Members.RemoveMember(r.Context(), c.ID, id)
		switch {
		case errors.Is(err, ErrNotFound):
			writeError(w, http.StatusNotFound, "not_found", "they are not a member")
			return
		case err != nil:
			serverError(w, r, err)
			return
		}
		logMember(r.Context(), u, id, "none", start)
		w.WriteHeader(http.StatusNoContent)
	}
}

// logMember records a change of members. The request's logger names the city.
func logMember(ctx context.Context, owner *User, memberID, role string, start time.Time) {
	logging.FromContext(ctx).Info("members.updated", zap.String("event", "members.updated"),
		zap.String("user_id", owner.ID), zap.String("member_id", memberID), zap.String("member_role", role),
		zap.Int64("duration_ms", time.Since(start).Milliseconds()))
}
