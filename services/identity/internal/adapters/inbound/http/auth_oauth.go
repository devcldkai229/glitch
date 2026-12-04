package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/devcldkai229/glitch/services/identity/internal/application/oauthgoogle"
)

// handleGoogleStart redirects the browser to Google. binding comes from the
// web route that set the matching HttpOnly cookie.
func handleGoogleStart(h *oauthgoogle.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		to, err := h.Start(r.Context(), r.URL.Query().Get("binding"))
		switch {
		case errors.Is(err, oauthgoogle.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_input", "binding is required")
			return
		case err != nil:
			writeError(w, http.StatusServiceUnavailable, "unavailable", "Google sign-in is not available")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.Redirect(w, r, to, http.StatusFound)
	}
}

// handleGoogleCallback always redirects (to the web completion route or to /login).
func handleGoogleCallback(h *oauthgoogle.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		to := h.Callback(r.Context(), q.Get("state"), q.Get("code"), q.Get("error"))
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.Redirect(w, r, to, http.StatusFound)
	}
}

type oauthExchangeRequest struct {
	Code  string `json:"code"`
	Proof string `json:"proof"`
}

// handleOAuthExchange trades a one-time login code for tokens (BFF only).
func handleOAuthExchange(h *oauthgoogle.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req oauthExchangeRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		out, err := h.Exchange(r.Context(), req.Code, req.Proof)
		req.Proof = ""
		switch {
		case errors.Is(err, oauthgoogle.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_input", "code and proof are required")
			return
		case errors.Is(err, oauthgoogle.ErrInvalidCode):
			writeError(w, http.StatusUnauthorized, "invalid_grant", "login code is invalid or expired")
			return
		case err != nil:
			writeError(w, http.StatusServiceUnavailable, "unavailable", "Google sign-in is not available")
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
