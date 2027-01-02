package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExchangingACodeFromGitHub(t *testing.T) {
	var form url.Values
	status := http.StatusOK
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "POST /login/oauth/access_token", r.Method+" "+r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Accept"))
		body, _ := io.ReadAll(r.Body)
		form, _ = url.ParseQuery(string(body))
		w.WriteHeader(status)
		if form.Get("code") == "good" {
			_, _ = io.WriteString(w, `{"access_token":"gho_ours"}`)
			return
		}
		_, _ = io.WriteString(w, `{"error":"bad_verification_code"}`)
	}))
	defer hub.Close()
	app := &GitHubApp{ClientID: "client-1", ClientSecret: "app-secret", WebURL: hub.URL}

	token, err := app.ExchangeCode(context.Background(), "good", "https://city.example.com/back")
	require.NoError(t, err)
	assert.Equal(t, "gho_ours", token)
	assert.Equal(t, url.Values{
		"client_id": {"client-1"}, "client_secret": {"app-secret"}, "code": {"good"},
		"redirect_uri": {"https://city.example.com/back"},
	}, form)

	_, err = app.ExchangeCode(context.Background(), "used", "https://city.example.com/back")
	require.ErrorIs(t, err, ErrNotOurToken)
	status = http.StatusInternalServerError
	_, err = app.ExchangeCode(context.Background(), "good", "https://city.example.com/back")
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrNotOurToken)
	assert.NotContains(t, err.Error(), "app-secret")
}
