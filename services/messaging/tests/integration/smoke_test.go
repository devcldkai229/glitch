package integration_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	httpapi "github.com/devcldkai229/glitch/services/messaging/internal/adapters/inbound/http"
)

func TestHealthLive(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(httpapi.NewMux(httpapi.Deps{}))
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
