package unit_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// authPost builds a JSON POST to a public /auth route, as the BFF sends it.
func authPost(path string, body io.Reader) *http.Request {
	r := httptest.NewRequest(http.MethodPost, path, body)
	r.Header.Set("Content-Type", "application/json")
	return r
}

// Public auth POSTs refuse bodies that are not declared JSON, so a
// cross-site form (text/plain, urlencoded) cannot reach them without a
// CORS preflight.
func TestAuthPostRequiresJSONContentType(t *testing.T) {
	t.Parallel()
	for _, ct := range []string{"", "text/plain", "application/x-www-form-urlencoded", "multipart/form-data; boundary=x"} {
		req := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{"email":"a@example.com","password":"x"}`))
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		rr := httptest.NewRecorder()
		loginMux(&resetPool{}).ServeHTTP(rr, req)
		if rr.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("content-type %q: status=%d", ct, rr.Code)
		}
	}
	req := authPost("/auth/login", strings.NewReader(`{"email":"a@example.com","password":"x"}`))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	rr := httptest.NewRecorder()
	loginMux(&resetPool{}).ServeHTTP(rr, req)
	if rr.Code == http.StatusUnsupportedMediaType {
		t.Fatal("application/json with charset must pass")
	}
}
