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
	"strings"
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
	WebURL       string // where a browser signs in, and codes are exchanged
}

// AuthorizeURL is where a browser goes to sign in. No scope is asked for: only
// who someone is.
func (g *GitHubApp) AuthorizeURL(redirectURI, state string) string {
	query := url.Values{"client_id": {g.ClientID}, "redirect_uri": {redirectURI}, "state": {state}}
	return g.WebURL + "/login/oauth/authorize?" + query.Encode()
}

// ExchangeCode returns the access token for the code that a browser brought
// back. ErrNotOurToken means that the code is not good.
func (g *GitHubApp) ExchangeCode(ctx context.Context, code, redirectURI string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, githubTimeout)
	defer cancel()
	form := url.Values{
		"client_id": {g.ClientID}, "client_secret": {g.ClientSecret}, "code": {code}, "redirect_uri": {redirectURI},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.WebURL+"/login/oauth/access_token",
		strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("exchange code: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("exchange code: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("exchange code: GitHub answered %d", res.StatusCode)
	}
	var answer struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxGitHubAnswerBytes)).Decode(&answer); err != nil {
		return "", fmt.Errorf("exchange code: %w", err)
	}
	switch {
	case answer.Error == "bad_verification_code":
		return "", ErrNotOurToken
	case answer.AccessToken == "":
		// The app is set up wrong: say how, for whoever runs the server.
		return "", fmt.Errorf("exchange code: GitHub refused: %q", answer.Error)
	}
	return answer.AccessToken, nil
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
