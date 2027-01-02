package citysync

import (
	"context"
	"net/http"
	"net/url"
)

// Member is a teammate who was invited to a city.
type Member struct {
	UserID   string `json:"userId"`
	Username string `json:"username"`
	Role     string `json:"role"` // "editor" or "viewer"
}

func membersPath(cityID string) string { return "/v1/cities/" + url.PathEscape(cityID) + "/members" }

// Members lists who a city is shared with. Only its owner may ask.
func (c *Client) Members(ctx context.Context, cityID string) ([]Member, error) {
	var answer struct {
		Members []Member `json:"members"`
	}
	err := c.call(ctx, http.MethodGet, membersPath(cityID), nil, &answer)
	return answer.Members, err
}

// Invite gives a GitHub user a role in a city, or changes the one they have.
func (c *Client) Invite(ctx context.Context, cityID, username, role string) (Member, error) {
	var member Member
	body := map[string]string{"username": username, "role": role}
	err := c.call(ctx, http.MethodPost, membersPath(cityID), body, &member)
	return member, err
}

// Uninvite takes a member out of a city.
func (c *Client) Uninvite(ctx context.Context, cityID, userID string) error {
	return c.call(ctx, http.MethodDelete, membersPath(cityID)+"/"+url.PathEscape(userID), nil, nil)
}
