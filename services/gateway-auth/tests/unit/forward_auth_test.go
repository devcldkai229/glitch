package unit_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	httpadapter "github.com/devcldkai229/glitch/services/gateway-auth/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/gateway-auth/internal/application/verify"
)

func TestForwardAuth_UnauthorizedWithoutToken(t *testing.T) {
	keys, err := ensureKeys("https://fixture.glitch.local/local", "glitch-local-client")
	if err != nil {
		t.Fatal(err)
	}
	mux := httpadapter.NewMux(httpadapter.Deps{
		Verifier: &verify.StaticVerifier{
			Issuer:    keys.Issuer,
			ClientID:  keys.Client,
			PublicKey: keys.Public,
		},
	})
	req := httptest.NewRequest(http.MethodGet, "/forward-auth", nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestForwardAuth_SetsActorHeaders(t *testing.T) {
	keys, err := ensureKeys("https://fixture.glitch.local/local", "glitch-local-client")
	if err != nil {
		t.Fatal(err)
	}
	mux := httpadapter.NewMux(httpadapter.Deps{
		Verifier: &verify.StaticVerifier{
			Issuer:    keys.Issuer,
			ClientID:  keys.Client,
			PublicKey: keys.Public,
		},
	})
	tok, err := keys.MintAccessToken("actor-42", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/forward-auth", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
	if got := rr.Header().Get("X-Glitch-Subject"); got != "actor-42" {
		t.Fatalf("subject=%q", got)
	}
	if got := rr.Header().Get("X-Glitch-Issuer"); got != keys.Issuer {
		t.Fatalf("issuer=%q", got)
	}
}

func TestHealthLive(t *testing.T) {
	keys, err := ensureKeys("https://fixture.glitch.local/local", "glitch-local-client")
	if err != nil {
		t.Fatal(err)
	}
	mux := httpadapter.NewMux(httpadapter.Deps{
		Verifier: &verify.StaticVerifier{
			Issuer:    keys.Issuer,
			ClientID:  keys.Client,
			PublicKey: keys.Public,
		},
	})
	req := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
}

// No route may mint tokens: they come from Identity only (GL-ADR-065).
func TestNoTokenMintingRoutes(t *testing.T) {
	keys, err := ensureKeys("https://auth.glitch.test", "glitch-web")
	if err != nil {
		t.Fatal(err)
	}
	mux := httpadapter.NewMux(httpadapter.Deps{Verifier: &verify.StaticVerifier{
		Issuer: keys.Issuer, ClientID: keys.Client, PublicKey: keys.Public,
	}})
	for _, path := range []string{"/fixture/token", "/.well-known/jwks.json"} {
		for _, m := range []string{http.MethodGet, http.MethodPost} {
			rr := httptest.NewRecorder()
			mux.ServeHTTP(rr, httptest.NewRequest(m, path, nil))
			if rr.Code != http.StatusNotFound && rr.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s = %d, want 404", m, path, rr.Code)
			}
		}
	}
}
