package httpapi

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"

	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/services/identity/internal/application/opsintrospect"
	"github.com/devcldkai229/glitch/services/identity/internal/application/staffenrol"
	"github.com/devcldkai229/glitch/services/identity/internal/application/stafflogin"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
)

// OpsDeps wires the staff realm (GL-ADR-068). A nil Login means the ops
// realm is not configured: every /ops and /internal/v1/ops route answers 503.
type OpsDeps struct {
	BFFKey     string // OPS_BFF_KEY: only the ops BFF may call /ops/auth/*
	Login      *stafflogin.Service
	Enrol      *staffenrol.Service
	Introspect *opsintrospect.Handler
	JWKS       func() []byte
	// V1 is Identity's own /ops/v1 (approvals, staff administration).
	V1 OpsV1Deps
	// ServiceKeys are the keys of the services that own /ops/v1 routes.
	ServiceKeys map[string]string
	// Center is users, cases, flags and the audit view.
	Center *OpsCenter
}

// headerClientUA carries the browser's user agent from the ops BFF; only its hash is stored.
const headerClientUA = "X-Glitch-Client-UA"

func registerOps(mux *http.ServeMux, d OpsDeps) {
	internalMW := requireServiceKey(d.ServiceKeys)
	bff := func(h http.HandlerFunc) http.Handler {
		if d.Login == nil {
			return opsDisabled()
		}
		return RequireInternalKey(d.BFFKey)(authPost(d.BFFKey, h))
	}
	mux.Handle("POST /ops/auth/login", bff(handleOpsLogin(d.Login, d.BFFKey)))
	mux.Handle("POST /ops/auth/mfa/totp/verify", bff(handleOpsVerify(d.Login, false, d.BFFKey)))
	mux.Handle("POST /ops/auth/mfa/recovery/verify", bff(handleOpsVerify(d.Login, true, d.BFFKey)))
	mux.Handle("POST /ops/auth/token", bff(handleOpsToken(d.Login)))
	mux.Handle("POST /ops/auth/step-up", bff(handleOpsStepUp(d.Login, d.BFFKey)))
	mux.Handle("POST /ops/auth/logout", bff(handleOpsLogout(d.Login)))
	mux.Handle("POST /ops/auth/invite/accept", bff(handleOpsAcceptInvite(d.Enrol)))
	mux.Handle("POST /ops/auth/mfa/totp/enrol", bff(handleOpsEnrol(d.Enrol)))

	registerOpsV1(mux, d.V1, internalMW)
	if d.Center != nil {
		d.Center.Register(mux)
		mux.Handle("GET /internal/v1/ops/flags", internalMW(d.Center.handleInternalFlags()))
	} else {
		mux.Handle("GET /internal/v1/ops/flags", opsDisabled())
	}

	if d.Introspect == nil || d.JWKS == nil {
		mux.Handle("POST /internal/v1/ops/introspect", opsDisabled())
		mux.Handle("GET /internal/v1/ops/jwks", opsDisabled())
		return
	}
	mux.Handle("POST /internal/v1/ops/introspect", internalMW(handleOpsIntrospect(d.Introspect)))
	mux.Handle("GET /internal/v1/ops/jwks", internalMW(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "max-age=300")
		_, _ = w.Write(d.JWKS())
	})))
}

func opsDisabled() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusServiceUnavailable, "ops_disabled", "the ops realm is not configured")
	})
}

func decodeOps(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
		return false
	}
	return true
}

func writeOpsAuthError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, stafflogin.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "email, password or code is not valid")
	case errors.Is(err, stafflogin.ErrSessionInactive):
		writeError(w, http.StatusUnauthorized, "session_inactive", "the ops session has ended")
	case errors.Is(err, stafflogin.ErrMFANotEnrolled):
		writeError(w, http.StatusForbidden, "mfa_not_enrolled", "MFA enrolment is required")
	case errors.Is(err, stafflogin.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid input")
	default:
		obs.Logf(r.Context(), "ops auth: internal error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
	}
}

func noStore(w http.ResponseWriter) { w.Header().Set("Cache-Control", "no-store") }

func handleOpsLogin(s *stafflogin.Service, bffKey string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if !decodeOps(w, r, &req) {
			return
		}
		out, err := s.Login(r.Context(), req.Email, req.Password, opsClient(r, bffKey))
		req.Password = ""
		if err != nil {
			writeOpsAuthError(w, r, err)
			return
		}
		noStore(w)
		writeJSON(w, http.StatusOK, map[string]any{
			"mfa_ticket": out.MFATicket, "factors": out.Factors, "expires_in": int(out.ExpiresIn.Seconds()),
		})
	}
}

func hashClient(kind, v string) []byte {
	if v == "" {
		return nil
	}
	sum := sha256.Sum256([]byte("glitch-ops-client-" + kind + "\x00" + v))
	return sum[:]
}

// opsClient is the browser behind the ops BFF: its IP (forwarded by the BFF
// and trusted only with the BFF key) is the source of the failure limits.
func opsClient(r *http.Request, bffKey string) stafflogin.Client {
	return stafflogin.Client{IPHash: hashClient("ip", clientIP(r, bffKey)), UAHash: hashClient("ua", r.Header.Get(headerClientUA))}
}

func handleOpsVerify(s *stafflogin.Service, recovery bool, bffKey string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MFATicket    string `json:"mfa_ticket"`
			Code         string `json:"code"`
			RecoveryCode string `json:"recovery_code"`
		}
		if !decodeOps(w, r, &req) {
			return
		}
		c := opsClient(r, bffKey)
		var out stafflogin.SessionResult
		var err error
		if recovery {
			out, err = s.VerifyRecovery(r.Context(), req.MFATicket, req.RecoveryCode, c)
		} else {
			out, err = s.VerifyTOTP(r.Context(), req.MFATicket, req.Code, c)
		}
		if err != nil {
			writeOpsAuthError(w, r, err)
			return
		}
		noStore(w)
		writeJSON(w, http.StatusOK, map[string]any{
			"session": out.Handle, "session_expires_at": out.ExpiresAt.UTC().Format(time.RFC3339),
			"idle_timeout_s": int(staff.SessionIdle.Seconds()),
			"staff":          map[string]any{"id": out.StaffID, "display_name": out.DisplayName, "roles": out.Roles},
		})
	}
}

type sessionRequest struct {
	Session string `json:"session"`
}

func handleOpsToken(s *stafflogin.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req sessionRequest
		if !decodeOps(w, r, &req) {
			return
		}
		out, err := s.Token(r.Context(), req.Session)
		if err != nil {
			writeOpsAuthError(w, r, err)
			return
		}
		noStore(w)
		writeJSON(w, http.StatusOK, map[string]any{
			"access_token": out.AccessToken, "token_type": "Bearer", "expires_in": int(out.ExpiresIn.Seconds()),
		})
	}
}

func handleOpsStepUp(s *stafflogin.Service, bffKey string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Session string `json:"session"`
			Code    string `json:"code"`
		}
		if !decodeOps(w, r, &req) {
			return
		}
		at, err := s.StepUp(r.Context(), req.Session, req.Code, opsClient(r, bffKey))
		if err != nil {
			writeOpsAuthError(w, r, err)
			return
		}
		noStore(w)
		writeJSON(w, http.StatusOK, map[string]any{"mfa_at": at.Unix()})
	}
}

func handleOpsLogout(s *stafflogin.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req sessionRequest
		if !decodeOps(w, r, &req) {
			return
		}
		if err := s.Logout(r.Context(), req.Session); err != nil {
			writeOpsAuthError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func writeEnrolError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, staffenrol.ErrInvalidTicket), errors.Is(err, staffenrol.ErrInvalidCode):
		writeError(w, http.StatusUnauthorized, "invalid_ticket", "the ticket or code is not valid")
	case errors.Is(err, staffenrol.ErrWeakPassword):
		writeError(w, http.StatusBadRequest, "weak_password", "the password does not meet the policy")
	case errors.Is(err, staffenrol.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "the account cannot be enrolled in its current state")
	default:
		obs.Logf(r.Context(), "ops enrol: internal error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
	}
}

func handleOpsAcceptInvite(s *staffenrol.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s == nil {
			opsDisabled().ServeHTTP(w, r)
			return
		}
		var req struct {
			InviteToken string `json:"invite_token"`
			Password    string `json:"password"`
		}
		if !decodeOps(w, r, &req) {
			return
		}
		out, err := s.AcceptInvite(r.Context(), req.InviteToken, req.Password)
		req.Password = ""
		if err != nil {
			writeEnrolError(w, r, err)
			return
		}
		noStore(w)
		writeJSON(w, http.StatusOK, map[string]any{"enrolment_ticket": out.EnrolmentTicket, "totp_uri": out.TOTPURI})
	}
}

func handleOpsEnrol(s *staffenrol.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s == nil {
			opsDisabled().ServeHTTP(w, r)
			return
		}
		var req struct {
			EnrolmentTicket string `json:"enrolment_ticket"`
			Code            string `json:"code"`
		}
		if !decodeOps(w, r, &req) {
			return
		}
		codes, err := s.Enrol(r.Context(), req.EnrolmentTicket, req.Code)
		if err != nil {
			writeEnrolError(w, r, err)
			return
		}
		noStore(w)
		writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
	}
}

func handleOpsIntrospect(h *opsintrospect.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req opsauth.IntrospectRequest
		if !decodeOps(w, r, &req) {
			return
		}
		d, err := h.Handle(r.Context(), req)
		if errors.Is(err, opsintrospect.ErrUnknownPermission) {
			writeError(w, http.StatusBadRequest, "invalid_input", "unknown permission")
			return
		}
		if err != nil {
			obs.Logf(r.Context(), "ops introspect: internal error: %v", err)
			writeError(w, http.StatusServiceUnavailable, "authority_unavailable", "introspection unavailable")
			return
		}
		noStore(w)
		writeJSON(w, http.StatusOK, d)
	})
}
