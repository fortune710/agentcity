// Package auth signs the CLI in with GitHub and keeps the session it gets.
package auth

import (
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
	gitHubURL       = "https://github.com"
	defaultInterval = 5 * time.Second // GitHub's minimum between polls
	slowDownStep    = 5 * time.Second
	requestTimeout  = 30 * time.Second
	maxAnswerBytes  = 1 << 20
)

var (
	// ErrExpired means the code was not entered in time.
	ErrExpired = errors.New("the code expired before it was entered")
	// ErrDenied means the user said no on GitHub.
	ErrDenied = errors.New("the sign-in was denied on GitHub")
)

// DeviceFlow is GitHub's sign-in for programs without a browser of their own:
// the user enters a short code on github.com while the program waits.
type DeviceFlow struct {
	ClientID string // the OAuth app's public id; no secret is involved
	BaseURL  string // empty means github.com
	HTTP     *http.Client
	Pause    func(context.Context, time.Duration) error // between polls; nil waits

	now func() time.Time
}

// DeviceCode is one sign-in in progress. DeviceCode is a secret; UserCode is
// what the user types.
type DeviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

// Start asks GitHub for a code. No scope is asked for: the public profile says
// who someone is.
func (f *DeviceFlow) Start(ctx context.Context) (DeviceCode, error) {
	var answer struct {
		DeviceCode
		Error string `json:"error"`
	}
	status, err := f.post(ctx, "/login/device/code", url.Values{"client_id": {f.ClientID}}, &answer)
	if err != nil {
		return DeviceCode{}, fmt.Errorf("ask GitHub for a code: %w", err)
	}
	if status != http.StatusOK || answer.DeviceCode.DeviceCode == "" || answer.UserCode == "" {
		return DeviceCode{}, fmt.Errorf("ask GitHub for a code: status %d %s", status, answer.Error)
	}
	return answer.DeviceCode, nil
}

// Wait polls until the user has entered the code, and returns GitHub's token.
func (f *DeviceFlow) Wait(ctx context.Context, code DeviceCode) (string, error) {
	now, pause := f.now, f.Pause
	if now == nil {
		now = time.Now
	}
	if pause == nil {
		pause = sleep
	}
	interval := max(time.Duration(code.Interval)*time.Second, defaultInterval)
	deadline := now().Add(time.Duration(code.ExpiresIn) * time.Second)
	form := url.Values{
		"client_id": {f.ClientID}, "device_code": {code.DeviceCode},
		"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"},
	}
	for {
		if err := pause(ctx, interval); err != nil {
			return "", err
		}
		if !now().Before(deadline) {
			return "", ErrExpired
		}
		var answer struct {
			AccessToken string `json:"access_token"`
			Error       string `json:"error"`
			Interval    int    `json:"interval"`
		}
		status, err := f.post(ctx, "/login/oauth/access_token", form, &answer)
		switch {
		case err != nil || status >= http.StatusInternalServerError: // a bad moment; the code still works
		case answer.AccessToken != "":
			return answer.AccessToken, nil
		case answer.Error == "authorization_pending":
		case answer.Error == "slow_down":
			interval = max(interval+slowDownStep, time.Duration(answer.Interval)*time.Second)
		case answer.Error == "expired_token":
			return "", ErrExpired
		case answer.Error == "access_denied":
			return "", ErrDenied
		default:
			return "", fmt.Errorf("GitHub refused the sign-in: status %d %s", status, answer.Error)
		}
	}
}

// post sends a form and decodes the JSON answer into into. A body that is not
// JSON is an error only when the status says the request worked.
func (f *DeviceFlow) post(ctx context.Context, path string, form url.Values, into any) (int, error) {
	base, client := f.BaseURL, f.HTTP
	if base == "" {
		base = gitHubURL
	}
	if client == nil {
		client = &http.Client{Timeout: requestTimeout}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = res.Body.Close() }()
	err = json.NewDecoder(io.LimitReader(res.Body, maxAnswerBytes)).Decode(into)
	if err != nil && res.StatusCode == http.StatusOK {
		return res.StatusCode, fmt.Errorf("read the answer: %w", err)
	}
	return res.StatusCode, nil
}

// sleep waits for d, or less when ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
