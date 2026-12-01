package obs_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// The breaker opens after 5 consecutive failures and then fails fast without
// calling the dependency; answers marked Benign (404, validation) never trip it.
func TestBreakerOpensOnFailuresNotOnBenignAnswers(t *testing.T) {
	ctx := context.Background()
	notFound := errors.New("not found")
	b := obs.NewBreaker("test", "benign-dep")
	for i := 0; i < 20; i++ {
		if err := b.Do(ctx, func(context.Context) error { return obs.Benign(notFound) }); !errors.Is(err, notFound) {
			t.Fatalf("benign answers pass through: %v", err)
		}
	}
	down := errors.New("connection refused")
	f := obs.NewBreaker("test", "flaky-dep")
	calls := 0
	for i := 0; i < 5; i++ {
		_ = f.Do(ctx, func(context.Context) error { calls++; return down })
	}
	err := f.Do(ctx, func(context.Context) error { calls++; return nil })
	if !errors.Is(err, obs.ErrOpen) || calls != 5 {
		t.Fatalf("open after 5 failures, no 6th call: err=%v calls=%d", err, calls)
	}
}

// The HTTP middleware labels metrics by the route pattern (bounded
// cardinality: ids never become labels) and keeps the status code.
func TestHTTPMiddlewareRecordsRoutePattern(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/things/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	h := obs.HTTP("obs-test", mux)
	for _, id := range []string{"a", "b", "c"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/things/"+id, nil))
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/nope", nil))
	want := `
# HELP http_server_requests_total HTTP requests by route pattern, method and status code.
# TYPE http_server_requests_total counter
http_server_requests_total{code="404",method="GET",route="unmatched",service="obs-test"} 1
http_server_requests_total{code="418",method="GET",route="GET /v1/things/{id}",service="obs-test"} 3
`
	if err := testutil.GatherAndCompare(obs.Registry, strings.NewReader(want), "http_server_requests_total"); err != nil {
		t.Fatal(err)
	}
}

// A WebSocket upgrade reaches the handler with the server's own
// ResponseWriter (it must be able to hijack the connection).
func TestHTTPMiddlewarePassesWebSocketUpgradeUnwrapped(t *testing.T) {
	mux := http.NewServeMux()
	hijackable := false
	mux.HandleFunc("GET /ws", func(w http.ResponseWriter, _ *http.Request) {
		_, hijackable = w.(http.Hijacker)
	})
	srv := httptest.NewServer(obs.HTTP("obs-ws-test", mux))
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/ws", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if !hijackable {
		t.Fatal("the upgrade handler must get a Hijacker")
	}
}
