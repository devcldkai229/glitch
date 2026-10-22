package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
)

type meResponse struct {
	ID                string  `json:"id"`
	Handle            string  `json:"handle"`
	DisplayName       string  `json:"display_name"`
	Status            string  `json:"status"`
	ProfileVisibility string  `json:"profile_visibility"`
	Bio               *string `json:"bio,omitempty"`
	Locale            *string `json:"locale,omitempty"`
	Timezone          *string `json:"timezone,omitempty"`
	LastSeenAt        *string `json:"last_seen_at,omitempty"`
	CreatedAt         string  `json:"created_at"`
	UpdatedAt         string  `json:"updated_at"`
}

func handleGetMe(h *getme.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		profile, err := h.Handle(r.Context(), getme.Input{
			Issuer:  p.Issuer,
			Subject: p.Subject,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toMeResponse(profile))
	}
}

func handleSyncMe(h *syncprofile.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		profile, err := h.Handle(r.Context(), syncprofile.Input{
			Issuer:  p.Issuer,
			Subject: p.Subject,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toMeResponse(profile))
	}
}

func writeAppError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, syncprofile.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "account is not allowed to access this resource")
	case errors.Is(err, syncprofile.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "could not allocate unique handle")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
	}
}

func toMeResponse(p userprofile.Profile) meResponse {
	var lastSeen *string
	if p.LastSeenAt != nil {
		s := p.LastSeenAt.UTC().Format(time.RFC3339)
		lastSeen = &s
	}
	return meResponse{
		ID:                p.ID.String(),
		Handle:            p.Handle,
		DisplayName:       p.DisplayName,
		Status:            string(p.Status),
		ProfileVisibility: string(p.ProfileVisibility),
		Bio:               p.Bio,
		Locale:            p.Locale,
		Timezone:          p.Timezone,
		LastSeenAt:        lastSeen,
		CreatedAt:         p.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:         p.UpdatedAt.UTC().Format(time.RFC3339),
	}
}
