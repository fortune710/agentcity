package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeGitHub answers the token endpoint with answers, one per poll; the last
// one repeats. An answer of "500" is a server error.
type fakeGitHub struct {
	answers []string
	polls   int
	asked   []string // client ids and device codes received
}

func (g *fakeGitHub) start(t *testing.T) (*DeviceFlow, *[]time.Duration) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login/device/code", func(w http.ResponseWriter, r *http.Request) {
		g.asked = append(g.asked, r.PostFormValue("client_id"))
		assert.Equal(t, "application/json", r.Header.Get("Accept"))
		assert.Empty(t, r.PostFormValue("scope"), "only the public profile is needed")
		_, _ = fmt.Fprint(w, `{"device_code":"dev-secret","user_code":"ABCD-1234",`+
			`"verification_uri":"https://github.com/login/device","expires_in":900,"interval":5}`)
	})
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		g.asked = append(g.asked, r.PostFormValue("device_code"))
		assert.Equal(t, "urn:ietf:params:oauth:grant-type:device_code", r.PostFormValue("grant_type"))
		answer := g.answers[min(g.polls, len(g.answers)-1)]
		g.polls++
		if answer == "500" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = fmt.Fprint(w, answer)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	var slept []time.Duration
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	flow := &DeviceFlow{
		ClientID: "client-1", BaseURL: srv.URL,
		now: func() time.Time { return now },
		sleep: func(ctx context.Context, d time.Duration) error {
			slept = append(slept, d)
			now = now.Add(d)
			return ctx.Err()
		},
	}
	return flow, &slept
}

const (
	pending  = `{"error":"authorization_pending"}`
	slowDown = `{"error":"slow_down","interval":10}`
	granted  = `{"access_token":"gho_secret","token_type":"bearer"}`
)

func TestSigningInWaitsForTheUserAndSlowsDownWhenTold(t *testing.T) {
	github := &fakeGitHub{answers: []string{pending, slowDown, pending, granted}}
	flow, slept := github.start(t)

	code, err := flow.Start(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "ABCD-1234", code.UserCode)
	assert.Equal(t, "https://github.com/login/device", code.VerificationURI)

	token, err := flow.Wait(context.Background(), code)
	require.NoError(t, err)
	assert.Equal(t, "gho_secret", token)
	assert.Equal(t, []time.Duration{5 * time.Second, 5 * time.Second, 10 * time.Second, 10 * time.Second}, *slept)
	assert.Equal(t, []string{"client-1", "dev-secret", "dev-secret", "dev-secret", "dev-secret"}, github.asked)
}

func TestSigningInEndsWhenGitHubSaysNo(t *testing.T) {
	for answer, want := range map[string]error{
		`{"error":"expired_token"}`: ErrExpired,
		`{"error":"access_denied"}`: ErrDenied,
	} {
		flow, _ := (&fakeGitHub{answers: []string{pending, answer}}).start(t)
		code, err := flow.Start(context.Background())
		require.NoError(t, err)
		_, err = flow.Wait(context.Background(), code)
		require.ErrorIs(t, err, want)
		assert.NotContains(t, err.Error(), "dev-secret")
	}
	flow, _ := (&fakeGitHub{answers: []string{`{"error":"device_flow_disabled"}`}}).start(t)
	_, err := flow.Wait(context.Background(), DeviceCode{DeviceCode: "dev-secret", ExpiresIn: 900})
	require.ErrorContains(t, err, "device_flow_disabled")
}

func TestSigningInGivesUpWhenTheCodeRunsOut(t *testing.T) {
	github := &fakeGitHub{answers: []string{pending}}
	flow, _ := github.start(t)
	_, err := flow.Wait(context.Background(), DeviceCode{DeviceCode: "d", Interval: 5, ExpiresIn: 12})
	require.ErrorIs(t, err, ErrExpired)
	assert.Equal(t, 2, github.polls)
}

func TestSigningInSurvivesABadMomentAndStopsWhenCancelled(t *testing.T) {
	flow, _ := (&fakeGitHub{answers: []string{"500", "not json", granted}}).start(t)
	token, err := flow.Wait(context.Background(), DeviceCode{DeviceCode: "d", ExpiresIn: 900})
	require.NoError(t, err)
	assert.Equal(t, "gho_secret", token)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = flow.Wait(ctx, DeviceCode{DeviceCode: "d", ExpiresIn: 900})
	require.ErrorIs(t, err, context.Canceled)
}

func TestStartReportsWhatGitHubRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"error":"Not Found"}`)
	}))
	defer srv.Close()
	_, err := (&DeviceFlow{ClientID: "nope", BaseURL: srv.URL}).Start(context.Background())
	require.ErrorContains(t, err, "404")
}

func TestTheRealClockCanBeInterrupted(t *testing.T) {
	require.NoError(t, sleep(context.Background(), time.Millisecond))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, sleep(ctx, time.Hour), context.Canceled)
}
