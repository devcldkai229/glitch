package unit_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	httpapi "github.com/devcldkai229/glitch/services/publishing/internal/adapters/inbound/http"
)

type pinger struct{ err error }

func (p pinger) Ping(context.Context) error { return p.err }

func TestHealthAndInternalKey(t *testing.T) {
	t.Parallel()
	register := func(mux *http.ServeMux, _, internalMW func(http.Handler) http.Handler) {
		mux.Handle("GET /internal/ping", internalMW(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})))
	}
	cases := []struct {
		name, path, key, cfgKey string
		db                      error
		want                    int
	}{
		{"live", "/health/live", "", "k", nil, http.StatusOK},
		{"ready", "/health/ready", "", "k", nil, http.StatusOK},
		{"ready db down", "/health/ready", "", "k", errors.New("down"), http.StatusServiceUnavailable},
		{"internal ok", "/internal/ping", "secret", "secret", nil, http.StatusNoContent},
		{"internal wrong key", "/internal/ping", "nope", "secret", nil, http.StatusUnauthorized},
		{"internal missing key", "/internal/ping", "", "secret", nil, http.StatusUnauthorized},
		{"internal not configured", "/internal/ping", "x", "", nil, http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		mux := httpapi.NewMux(httpapi.Deps{DB: pinger{c.db}, InternalKey: c.cfgKey, Register: register})
		req := httptest.NewRequest(http.MethodGet, c.path, nil)
		if c.key != "" {
			req.Header.Set("X-Glitch-Internal-Key", c.key)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, rec.Code, c.want)
		}
	}
}
