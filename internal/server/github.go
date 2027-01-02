package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	githubTimeout        = 10 * time.Second
	maxGitHubAnswerBytes = 1 << 20
)

// ErrNotOurToken means GitHub does not know the token as one of our app's.
var ErrNotOurToken = errors.New("not a token of this OAuth app")

// TokenChecker says whose a GitHub access token is.
type TokenChecker interface {
	CheckToken(ctx context.Context, token string) (GitHubProfile, error)
}

// GitHubApp checks tokens as the OAuth app that issued them. Asking only for
// the token's user would also accept a token that someone handed to another
// app, which could then sign in here as them.
type GitHubApp struct {
	ClientID     string
	ClientSecret string
	APIURL       string
}

// CheckToken returns the user of a token that this app issued.
func (g *GitHubApp) CheckToken(ctx context.Context, token string) (GitHubProfile, error) {
	ctx, cancel := context.WithTimeout(ctx, githubTimeout)
	defer cancel()
	body, err := json.Marshal(map[string]string{"access_token": token})
	if err != nil {
		return GitHubProfile{}, fmt.Errorf("encode token check: %w", err)
	}
	endpoint := g.APIURL + "/applications/" + url.PathEscape(g.ClientID) + "/token"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return GitHubProfile{}, fmt.Errorf("check token: %w", err)
	}
	req.SetBasicAuth(g.ClientID, g.ClientSecret)
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return GitHubProfile{}, fmt.Errorf("check token: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusUnprocessableEntity:
		return GitHubProfile{}, ErrNotOurToken
	default:
		return GitHubProfile{}, fmt.Errorf("check token: GitHub answered %d", res.StatusCode)
	}
	var answer struct {
		User struct {
			ID        int64  `json:"id"`
			Login     string `json:"login"`
			AvatarURL string `json:"avatar_url"`
		} `json:"user"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxGitHubAnswerBytes)).Decode(&answer); err != nil {
		return GitHubProfile{}, fmt.Errorf("check token: %w", err)
	}
	if answer.User.ID == 0 {
		return GitHubProfile{}, errors.New("check token: GitHub named no user")
	}
	return GitHubProfile{ID: answer.User.ID, Username: answer.User.Login, AvatarURL: answer.User.AvatarURL}, nil
}
