package unit_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	httpadapter "github.com/devcldkai229/glitch/services/gateway-auth/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/gateway-auth/internal/application/verify"
)

type stubVerifier struct {
	err error
}

func (s stubVerifier) Verify(context.Context, string) (verify.Claims, error) {
	if s.err != nil {
		return verify.Claims{}, s.err
	}
	return verify.Claims{Subject: "s", Issuer: "i", TokenUse: "access", ClientID: "c"}, nil
}

func TestForwardAuth_JWKSUnavailableReturns503(t *testing.T) {
	mux := httpadapter.NewMux(httpadapter.Deps{
		Verifier: stubVerifier{err: verify.ErrJWKSUnavailable},
	})
	req := httptest.NewRequest(http.MethodGet, "/forward-auth", nil)
	req.Header.Set("Authorization", "Bearer x")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d want 503", rr.Code)
	}
}

func TestForwardAuth_InvalidTokenReturns401(t *testing.T) {
	mux := httpadapter.NewMux(httpadapter.Deps{
		Verifier: stubVerifier{err: verify.ErrInvalidToken},
	})
	req := httptest.NewRequest(http.MethodGet, "/forward-auth", nil)
	req.Header.Set("Authorization", "Bearer x")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d want 401", rr.Code)
	}
}

func TestForwardAuth_WrappedJWKSUnavailableReturns503(t *testing.T) {
	mux := httpadapter.NewMux(httpadapter.Deps{
		Verifier: stubVerifier{err: errors.Join(verify.ErrJWKSUnavailable, errors.New("dial tcp"))},
	})
	req := httptest.NewRequest(http.MethodGet, "/forward-auth", nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d want 503", rr.Code)
	}
}
