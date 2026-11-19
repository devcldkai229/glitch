package integration_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	httpapi "github.com/devcldkai229/glitch/services/notification/internal/adapters/inbound/http"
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
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Fatalf("status = %d body = %q", resp.StatusCode, body)
	}
}
