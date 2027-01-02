package citysync

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/fortune710/agentcity/internal/auth"
)

// What a server can say no with. ErrUnavailable is worth trying again later.
var (
	ErrUnauthorized = errors.New("the server does not accept this session")
	ErrForbidden    = errors.New("you may not do that with this city")
	ErrNotFound     = errors.New("the server has no such city")
	ErrNoSuchUser   = errors.New("the server does not know that user")
	ErrConflict     = errors.New("the city changed on the server")
	ErrRejected     = errors.New("the server refused the city")
	ErrUnavailable  = errors.New("the server cannot take this right now")
)

const (
	callTimeout    = time.Minute
	maxAnswerBytes = 128 << 20 // a very large city
)

// State is where a city stands on the server.
type State struct {
	CityID      string  `json:"cityId"`
	Version     int64   `json:"version"`
	LayoutHash  string  `json:"layoutHash"`
	MetricsHash string  `json:"metricsHash"`
	CommitSHA   *string `json:"commitSha"`
}

// Remote is a city as the server holds it.
type Remote struct {
	State
	Visibility   string   `json:"visibility"`
	Verification string   `json:"verification"`
	Document     Document `json:"document"`
}

// Client talks to a sync server as one signed-in user.
type Client struct {
	Host   string // as auth.NormalizeHost returns it
	Token  string
	Header http.Header // sent with every request
	HTTP   *http.Client

	Uploaded int // bytes sent, compressed
}

// Create stores a city for the first time.
func (c *Client) Create(ctx context.Context, doc Document) (State, error) {
	var state State
	err := c.call(ctx, http.MethodPost, "/v1/cities", doc, &state)
	if err == nil && state.CityID == "" {
		err = fmt.Errorf("%s gave the city no id", c.Host)
	}
	return state, err
}

// Head says where a city stands without sending it.
func (c *Client) Head(ctx context.Context, cityID string) (State, error) {
	var state State
	err := c.call(ctx, http.MethodGet, "/v1/cities/"+url.PathEscape(cityID)+"/head", nil, &state)
	return state, err
}

// Get fetches a whole city.
func (c *Client) Get(ctx context.Context, cityID string) (Remote, error) {
	var remote Remote
	err := c.call(ctx, http.MethodGet, "/v1/cities/"+url.PathEscape(cityID), nil, &remote)
	return remote, err
}

// Patch changes a city, provided it is still at baseVersion.
func (c *Client) Patch(ctx context.Context, cityID string, baseVersion int64, ops []Op) (State, error) {
	var state State
	body := map[string]any{"baseVersion": baseVersion, "ops": ops}
	err := c.call(ctx, http.MethodPatch, "/v1/cities/"+url.PathEscape(cityID), body, &state)
	return state, err
}

func (c *Client) call(ctx context.Context, method, path string, body, into any) error {
	var payload bytes.Buffer
	if body != nil {
		zw := gzip.NewWriter(&payload)
		if err := errors.Join(json.NewEncoder(zw).Encode(body), zw.Close()); err != nil {
			return fmt.Errorf("encode city: %w", err)
		}
	}
	size := payload.Len()
	req, err := http.NewRequestWithContext(ctx, method, c.Host+path, &payload)
	if err != nil {
		return fmt.Errorf("call server: %w", err)
	}
	for name, values := range c.Header {
		req.Header[name] = values
	}
	if req.Header.Get("X-Request-Id") == "" {
		req.Header.Set("X-Request-Id", auth.NewRequestID())
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Content-Encoding", "gzip")
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	client := http.Client{Timeout: callTimeout}
	if c.HTTP != nil {
		client = *c.HTTP
	}
	// Following a redirect could carry the token to somewhere the user did not name.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = res.Body.Close() }()
	c.Uploaded += size
	answer := io.LimitReader(res.Body, maxAnswerBytes)
	if res.StatusCode >= http.StatusMultipleChoices {
		return refused(res.StatusCode, answer)
	}
	if into == nil {
		return nil
	}
	if err := json.NewDecoder(answer).Decode(into); err != nil {
		return fmt.Errorf("read the answer of %s: %w", c.Host, err)
	}
	return nil
}

func refused(status int, body io.Reader) error {
	var answer struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.NewDecoder(body).Decode(&answer) // the status says enough without it
	message := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) { // it is shown in the user's terminal
			return -1
		}
		return r
	}, answer.Error.Message)
	kind := ErrUnavailable
	switch status {
	case http.StatusUnauthorized:
		kind = ErrUnauthorized
	case http.StatusForbidden:
		kind = ErrForbidden
	case http.StatusNotFound:
		kind = ErrNotFound
		if answer.Error.Code == "user_not_found" {
			kind = ErrNoSuchUser
		}
	case http.StatusConflict:
		kind = ErrConflict
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge,
		http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity:
		kind = ErrRejected
	}
	return fmt.Errorf("%w (%d %s)", kind, status, message)
}
