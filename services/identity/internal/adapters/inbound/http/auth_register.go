package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/devcldkai229/glitch/services/identity/internal/application/confirmreset"
	"github.com/devcldkai229/glitch/services/identity/internal/application/forgotpassword"
	"github.com/devcldkai229/glitch/services/identity/internal/application/login"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resendverification"
	"github.com/devcldkai229/glitch/services/identity/internal/application/verifyemail"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type verifyEmailRequest struct {
	Email  string `json:"email"`
	Code   string `json:"code"`
	Ticket string `json:"ticket"`
}

type emailOnlyRequest struct {
	Email string `json:"email"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func handleLogin(h *login.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "login not configured")
			return
		}
		var req loginRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		out, err := h.Handle(r.Context(), login.Input{Email: req.Email, Password: req.Password})
		req.Password = ""
		if err != nil {
			writeAuthError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"access_token":  out.AccessToken,
			"id_token":      out.IDToken,
			"refresh_token": out.RefreshToken,
			"expires_in":    out.ExpiresIn,
			"token_type":    out.TokenType,
		})
	}
}

func handleRegister(h *register.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req registerRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		out, err := h.Handle(r.Context(), register.Input{Email: req.Email, Password: req.Password})
		// Clear password from stack-friendly reuse (best-effort; do not log req).
		req.Password = ""
		if err != nil {
			writeAuthError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"email":               out.Email,
			"user_confirmed":      out.UserConfirmed,
			"verification_ticket": out.VerificationTicket,
		})
	}
}

func handleVerifyEmail(h *verifyemail.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req verifyEmailRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		out, err := h.Handle(r.Context(), verifyemail.Input{Email: req.Email, Code: req.Code, Ticket: req.Ticket})
		req.Code, req.Ticket = "", ""
		if err != nil {
			writeAuthError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"email":     out.Email,
			"confirmed": true,
		})
	}
}

func handleResendVerification(h *resendverification.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req emailOnlyRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		out, err := h.Handle(r.Context(), resendverification.Input{Email: req.Email})
		if err != nil {
			writeAuthError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"email": out.Email,
		})
	}
}

func handleForgotPassword(h *forgotpassword.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req emailOnlyRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		out, err := h.Handle(r.Context(), forgotpassword.Input{Email: req.Email})
		if err != nil {
			writeAuthError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"email": out.Email})
	}
}

type confirmResetRequest struct {
	Email       string `json:"email"`
	Code        string `json:"code"`
	NewPassword string `json:"new_password"`
}

func handleConfirmPasswordReset(h *confirmreset.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "password reset not configured")
			return
		}
		var req confirmResetRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		out, err := h.Handle(r.Context(), confirmreset.Input{
			Email:       req.Email,
			Code:        req.Code,
			NewPassword: req.NewPassword,
		})
		req.Code, req.NewPassword = "", ""
		if err != nil {
			writeAuthError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"email": out.Email})
	}
}

func writeAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, register.ErrInvalidInput),
		errors.Is(err, login.ErrInvalidInput),
		errors.Is(err, forgotpassword.ErrInvalidInput),
		errors.Is(err, confirmreset.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid email or password")
	case errors.Is(err, verifyemail.ErrInvalidInput), errors.Is(err, resendverification.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid email or verification code")
	case errors.Is(err, login.ErrNotAuthorized):
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
	case errors.Is(err, login.ErrUserNotConfirmed):
		writeError(w, http.StatusForbidden, "unconfirmed", "email is not confirmed")
	case errors.Is(err, register.ErrEmailTaken):
		writeError(w, http.StatusConflict, "email_taken", "email is already registered")
	case errors.Is(err, verifyemail.ErrInvalidCode), errors.Is(err, confirmreset.ErrInvalidCode):
		writeError(w, http.StatusBadRequest, "invalid_code", "invalid or expired verification code")
	case errors.Is(err, verifyemail.ErrUserNotFound), errors.Is(err, resendverification.ErrUserNotFound):
		writeError(w, http.StatusNotFound, "user_not_found", "no pending registration for this email")
	case errors.Is(err, verifyemail.ErrAlreadyDone), errors.Is(err, resendverification.ErrAlreadyDone):
		writeError(w, http.StatusConflict, "already_confirmed", "email is already confirmed")
	case errors.Is(err, verifyemail.ErrNotAuthorized), errors.Is(err, resendverification.ErrNotAuthorized):
		writeError(w, http.StatusBadRequest, "not_authorized", "operation not allowed for this account")
	case errors.Is(err, ports.ErrInvalidRefresh):
		writeError(w, http.StatusUnauthorized, "invalid_grant", "refresh token is invalid or expired")
	case errors.Is(err, register.ErrRateLimited),
		errors.Is(err, login.ErrRateLimited),
		errors.Is(err, forgotpassword.ErrRateLimited),
		errors.Is(err, confirmreset.ErrRateLimited),
		errors.Is(err, ports.ErrAuthRateLimited):
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many attempts; try again later")
	case errors.Is(err, register.ErrUnavailable),
		errors.Is(err, login.ErrUnavailable),
		errors.Is(err, forgotpassword.ErrUnavailable),
		errors.Is(err, confirmreset.ErrUnavailable),
		errors.Is(err, ports.ErrAuthUnavailable):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "identity provider temporarily unavailable")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
	}
}
