package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// handleRefresh rotates a refresh token (BFF only; the browser never holds one).
func handleRefresh(t ports.TokenSessions) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if t == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "token service not configured")
			return
		}
		var req refreshRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil || req.RefreshToken == "" {
			writeError(w, http.StatusBadRequest, "invalid_input", "refresh_token is required")
			return
		}
		out, err := t.Refresh(r.Context(), req.RefreshToken)
		req.RefreshToken = ""
		if err != nil {
			writeAuthError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{
			"access_token":  out.AccessToken,
			"refresh_token": out.RefreshToken,
			"expires_in":    out.ExpiresIn,
			"token_type":    out.TokenType,
		})
	}
}

// handleLogout revokes the refresh-token family. It always answers 204 for a
// well-formed request, so it cannot be used to probe tokens.
func handleLogout(t ports.TokenSessions) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if t == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "token service not configured")
			return
		}
		var req refreshRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		if err := t.Revoke(r.Context(), req.RefreshToken); err != nil {
			writeAuthError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// handleJWKS publishes the public signing keys for every GLITCH verifier.
func handleJWKS(jwks func() []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if jwks == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "signing keys not configured")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write(jwks())
	}
}

// handleOpenIDConfig is a minimal discovery document (issuer + jwks_uri).
func handleOpenIDConfig(issuer, jwksURI string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if issuer == "" {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "issuer not configured")
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=300")
		writeJSON(w, http.StatusOK, map[string]any{
			"issuer":                                issuer,
			"jwks_uri":                              jwksURI,
			"id_token_signing_alg_values_supported": []string{"RS256"},
			"token_endpoint_auth_methods_supported": []string{"none"},
		})
	}
}
