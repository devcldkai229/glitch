package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/application/avatar"
	"github.com/devcldkai229/glitch/services/identity/internal/application/completeonboarding"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/interests"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/updateprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
)

type meResponse struct {
	ID                    string  `json:"id"`
	Handle                string  `json:"handle"`
	DisplayName           string  `json:"display_name"`
	Status                string  `json:"status"`
	ProfileVisibility     string  `json:"profile_visibility"`
	Bio                   *string `json:"bio,omitempty"`
	Locale                *string `json:"locale,omitempty"`
	Timezone              *string `json:"timezone,omitempty"`
	AvatarKind            string  `json:"avatar_kind"`
	AvatarStyle           *string `json:"avatar_style,omitempty"`
	AvatarSeed            *string `json:"avatar_seed,omitempty"`
	AvatarObjectKey       *string `json:"avatar_object_key,omitempty"`
	OnboardingCompletedAt *string `json:"onboarding_completed_at,omitempty"`
	LastSeenAt            *string `json:"last_seen_at,omitempty"`
	CreatedAt             string  `json:"created_at"`
	UpdatedAt             string  `json:"updated_at"`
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

type patchMeRequest struct {
	DisplayName *string `json:"display_name"`
	Handle      *string `json:"handle"`
	AvatarKind  *string `json:"avatar_kind"`
	AvatarStyle *string `json:"avatar_style"`
	AvatarSeed  *string `json:"avatar_seed"`
}

func handlePatchMe(h *updateprofile.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		var req patchMeRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		profile, err := h.Handle(r.Context(), updateprofile.Input{
			Issuer:      p.Issuer,
			Subject:     p.Subject,
			DisplayName: req.DisplayName,
			Handle:      req.Handle,
			AvatarKind:  req.AvatarKind,
			AvatarStyle: req.AvatarStyle,
			AvatarSeed:  req.AvatarSeed,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toMeResponse(profile))
	}
}

func handleListTopics(h *interests.ListTopicsHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		topics, err := h.Handle(r.Context())
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(topics))
		for _, t := range topics {
			items = append(items, map[string]any{
				"key":   t.TopicKey,
				"label": t.Label,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"topics": items})
	}
}

func handleGetInterests(h *interests.GetHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		rows, err := h.Handle(r.Context(), interests.GetInput{Issuer: p.Issuer, Subject: p.Subject})
		if err != nil {
			writeAppError(w, err)
			return
		}
		keys := make([]string, 0, len(rows))
		for _, row := range rows {
			keys = append(keys, row.TopicKey)
		}
		writeJSON(w, http.StatusOK, map[string]any{"topic_keys": keys})
	}
}

type putInterestsRequest struct {
	TopicKeys []string `json:"topic_keys"`
}

func handlePutInterests(h *interests.PutHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		var req putInterestsRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		if req.TopicKeys == nil {
			req.TopicKeys = []string{}
		}
		rows, err := h.Handle(r.Context(), interests.PutInput{
			Issuer:    p.Issuer,
			Subject:   p.Subject,
			TopicKeys: req.TopicKeys,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		keys := make([]string, 0, len(rows))
		for _, row := range rows {
			keys = append(keys, row.TopicKey)
		}
		writeJSON(w, http.StatusOK, map[string]any{"topic_keys": keys})
	}
}

func handleCompleteOnboarding(h *completeonboarding.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		profile, err := h.Handle(r.Context(), completeonboarding.Input{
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

type uploadIntentRequest struct {
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

func handleAvatarUploadIntent(h *avatar.IntentHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "object storage not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		var req uploadIntentRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		out, err := h.Handle(r.Context(), avatar.IntentInput{
			Issuer:      p.Issuer,
			Subject:     p.Subject,
			ContentType: req.ContentType,
			Size:        req.Size,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"object_key":   out.ObjectKey,
			"upload_url":   out.UploadURL,
			"expires_in":   out.ExpiresIn,
			"max_bytes":    out.MaxBytes,
			"content_type": out.ContentType,
		})
	}
}

type avatarCompleteRequest struct {
	ObjectKey string `json:"object_key"`
}

func handleAvatarComplete(h *avatar.CompleteHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "object storage not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		var req avatarCompleteRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		profile, err := h.Handle(r.Context(), avatar.CompleteInput{
			Issuer:    p.Issuer,
			Subject:   p.Subject,
			ObjectKey: req.ObjectKey,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toMeResponse(profile))
	}
}

func handleAvatarAccess(h *avatar.AccessHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "object storage not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		out, err := h.Handle(r.Context(), p.Issuer, p.Subject)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"url":        out.URL,
			"expires_in": out.ExpiresIn,
		})
	}
}

func writeAppError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, syncprofile.ErrForbidden),
		errors.Is(err, updateprofile.ErrForbidden),
		errors.Is(err, interests.ErrForbidden),
		errors.Is(err, completeonboarding.ErrForbidden),
		errors.Is(err, avatar.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "account is not allowed to access this resource")
	case errors.Is(err, syncprofile.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "could not allocate unique handle")
	case errors.Is(err, updateprofile.ErrHandleTaken):
		writeError(w, http.StatusConflict, "handle_taken", "username is already taken")
	case errors.Is(err, updateprofile.ErrInvalidInput),
		errors.Is(err, interests.ErrInvalidInput),
		errors.Is(err, avatar.ErrInvalidInput),
		errors.Is(err, completeonboarding.ErrIncomplete):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid request")
	case errors.Is(err, interests.ErrUnknownTopic):
		writeError(w, http.StatusBadRequest, "unknown_topic", "one or more topic keys are not supported")
	case errors.Is(err, updateprofile.ErrNotFound),
		errors.Is(err, interests.ErrNotFound),
		errors.Is(err, completeonboarding.ErrNotFound),
		errors.Is(err, avatar.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "resource not found")
	case errors.Is(err, avatar.ErrObjectMissing):
		writeError(w, http.StatusBadRequest, "object_missing", "uploaded object not found")
	case errors.Is(err, avatar.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "object storage temporarily unavailable")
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
	var onboarded *string
	if p.OnboardingCompletedAt != nil {
		s := p.OnboardingCompletedAt.UTC().Format(time.RFC3339)
		onboarded = &s
	}
	kind := string(p.AvatarKind)
	if kind == "" {
		kind = string(userprofile.AvatarKindNone)
	}
	return meResponse{
		ID:                    p.ID.String(),
		Handle:                p.Handle,
		DisplayName:           p.DisplayName,
		Status:                string(p.Status),
		ProfileVisibility:     string(p.ProfileVisibility),
		Bio:                   p.Bio,
		Locale:                p.Locale,
		Timezone:              p.Timezone,
		AvatarKind:            kind,
		AvatarStyle:           p.AvatarStyle,
		AvatarSeed:            p.AvatarSeed,
		AvatarObjectKey:       p.AvatarObjectKey,
		OnboardingCompletedAt: onboarded,
		LastSeenAt:            lastSeen,
		CreatedAt:             p.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:             p.UpdatedAt.UTC().Format(time.RFC3339),
	}
}
