package unit_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	httpadapter "github.com/devcldkai229/glitch/services/gateway-auth/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/gateway-auth/internal/application/fixture"
	"github.com/devcldkai229/glitch/services/gateway-auth/internal/application/verify"
)

func TestForwardAuth_UnauthorizedWithoutToken(t *testing.T) {
	keys, err := fixture.Ensure("https://fixture.glitch.local/local", "glitch-local-client")
	if err != nil {
		t.Fatal(err)
	}
	mux := httpadapter.NewMux(httpadapter.Deps{
		Verifier: &verify.StaticVerifier{
			Issuer:    keys.Issuer,
			ClientID:  keys.Client,
			PublicKey: keys.Public,
		},
		Fixture: keys,
	})
	req := httptest.NewRequest(http.MethodGet, "/forward-auth", nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestForwardAuth_SetsActorHeaders(t *testing.T) {
	keys, err := fixture.Ensure("https://fixture.glitch.local/local", "glitch-local-client")
	if err != nil {
		t.Fatal(err)
	}
	mux := httpadapter.NewMux(httpadapter.Deps{
		Verifier: &verify.StaticVerifier{
			Issuer:    keys.Issuer,
			ClientID:  keys.Client,
			PublicKey: keys.Public,
		},
		Fixture: keys,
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
	keys, err := fixture.Ensure("https://fixture.glitch.local/local", "glitch-local-client")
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
