package integration_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	httpapi "github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
)

type rejectVerifier struct{}

func (rejectVerifier) Verify(context.Context, string) (auth.Claims, error) {
	return auth.Claims{}, auth.ErrMissingToken
}

func testMux() http.Handler {
	syncH := &syncprofile.Handler{Repo: nil} // unused for health
	return httpapi.NewMux(httpapi.Deps{
		Verifier: rejectVerifier{},
		GetMe:    &getme.Handler{Sync: syncH},
		Sync:     syncH,
	})
}

func TestHealthLive(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(testMux())
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/health/live")
	if err != nil {
		t.Fatalf("GET /health/live: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(body) != "ok" {
		t.Fatalf("body = %q, want ok", string(body))
	}
}

func TestMeRequiresAuth(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(testMux())
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/me")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d want 401", resp.StatusCode)
	}
}
