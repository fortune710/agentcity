package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

// ErrUnauthorized means the server does not accept the session.
var ErrUnauthorized = errors.New("the server does not accept this session")

// NormalizeHost turns what a user typed into the address of a server. Only this
// machine may be reached without TLS. Errors never quote the input, which could
// hold a password.
func NormalizeHost(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return "", errors.New("the server address is not a URL")
	}
	scheme := strings.ToLower(u.Scheme)
	ip := net.ParseIP(u.Hostname())
	local := strings.EqualFold(u.Hostname(), "localhost") || (ip != nil && ip.IsLoopback())
	switch {
	case u.User != nil:
		return "", errors.New("the server address must not hold a user name or password")
	case (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "":
		return "", errors.New("give the server's address alone, without a path")
	case scheme != "https" && (scheme != "http" || !local):
		return "", errors.New("the server address must start with https://")
	}
	return scheme + "://" + strings.ToLower(u.Host), nil
}

// Server is the sync server's sign-in API.
type Server struct {
	Host   string      // as NormalizeHost returns it
	Header http.Header // sent with every request
	HTTP   *http.Client
}

// ClientID asks which OAuth app to sign in with.
func (s *Server) ClientID(ctx context.Context) (string, error) {
	var answer struct {
		ClientID string `json:"clientId"`
	}
	if err := s.call(ctx, http.MethodGet, "/v1/auth/github/config", "", nil, &answer); err != nil {
		return "", err
	}
	if answer.ClientID == "" {
		return "", fmt.Errorf("%s is not an AgentCity server", s.Host)
	}
	return answer.ClientID, nil
}

// Exchange turns GitHub's token into a session on this server.
func (s *Server) Exchange(ctx context.Context, githubToken string) (Credential, error) {
	var answer struct {
		Token string `json:"token"`
		User  struct {
			Username string `json:"username"`
		} `json:"user"`
	}
	body := map[string]string{"accessToken": githubToken}
	if err := s.call(ctx, http.MethodPost, "/v1/auth/github/exchange", "", body, &answer); err != nil {
		return Credential{}, err
	}
	if answer.Token == "" {
		return Credential{}, fmt.Errorf("%s gave no session", s.Host)
	}
	return Credential{Token: answer.Token, Username: printable(answer.User.Username)}, nil
}

// Logout revokes a session.
func (s *Server) Logout(ctx context.Context, token string) error {
	return s.call(ctx, http.MethodPost, "/v1/auth/logout", token, nil, nil)
}

func (s *Server) call(ctx context.Context, method, path, token string, body, into any) error {
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.Host+path, payload)
	if err != nil {
		return fmt.Errorf("call server: %w", err)
	}
	for name, values := range s.Header {
		req.Header[name] = values
	}
	if req.Header.Get("X-Request-Id") == "" {
		req.Header.Set("X-Request-Id", NewRequestID())
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := http.Client{Timeout: requestTimeout}
	if s.HTTP != nil {
		client = *s.HTTP
	}
	// Following a redirect could carry a token to somewhere the user did not name.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("call %s: %w", s.Host, err)
	}
	defer func() { _ = res.Body.Close() }()
	answer := io.LimitReader(res.Body, maxAnswerBytes)
	if res.StatusCode >= http.StatusMultipleChoices {
		return s.refused(res.StatusCode, answer)
	}
	if into == nil {
		return nil
	}
	if err := json.NewDecoder(answer).Decode(into); err != nil {
		return fmt.Errorf("read the answer of %s: %w", s.Host, err)
	}
	return nil
}

func (s *Server) refused(status int, body io.Reader) error {
	var answer struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.NewDecoder(body).Decode(&answer) // the status says enough without it
	message := printable(answer.Error.Message)
	if status == http.StatusUnauthorized {
		return fmt.Errorf("%w: %s", ErrUnauthorized, message)
	}
	return fmt.Errorf("%s answered %d %s", s.Host, status, message)
}

// printable drops what could drive the terminal that a server's text is shown
// in, or reorder what is around it.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, text)
}

// NewRequestID names one request in the logs of both ends.
func NewRequestID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // documented never to fail on supported systems
	return hex.EncodeToString(b[:])
}
