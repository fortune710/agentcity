package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestACityIsGzippedOnlyForAClientThatTakesIt(t *testing.T) {
	for offered, want := range map[string]string{
		"":                  "",
		"br":                "",
		"gzip":              "gzip",
		"br, gzip;q=0.5":    "gzip",
		"GZIP":              "gzip",
		"gzip;q=0":          "",
		"br, gzip; q=0.000": "",
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Encoding", offered)
		w := httptest.NewRecorder()
		writeCompressed(w, r, map[string]string{"name": "shop"})
		assert.Equal(t, want, w.Header().Get("Content-Encoding"), offered)
	}
}
