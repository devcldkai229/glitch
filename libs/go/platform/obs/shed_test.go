package obs

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestShedRefusesPublicFirstAndNeverHealth(t *testing.T) {
	t.Setenv("HTTP_MAX_INFLIGHT", "2")
	release, entered := make(chan struct{}), make(chan struct{}, 10)
	h := shed("test", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			entered <- struct{}{}
			<-release
		}
	}))
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		return rec
	}
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { get("/slow") })
		<-entered
	}
	if rec := get("/v1/x"); rec.Code != 503 || rec.Header().Get("Retry-After") == "" {
		t.Errorf("public request over the limit: %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	}
	if rec := get("/internal/v1/x"); rec.Code != 200 {
		t.Errorf("internal request: %d, want room left", rec.Code)
	}
	if rec := get("/health/live"); rec.Code != 200 {
		t.Errorf("health: %d", rec.Code)
	}
	close(release)
	wg.Wait()
	if rec := get("/v1/x"); rec.Code != 200 {
		t.Errorf("after the crowd left: %d", rec.Code)
	}
}
