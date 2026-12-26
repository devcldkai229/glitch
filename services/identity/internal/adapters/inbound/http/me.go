package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/application/avatar"
	"github.com/devcldkai229/glitch/services/identity/internal/application/canceldeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/checkblocks"
	"github.com/devcldkai229/glitch/services/identity/internal/application/completeonboarding"
	"github.com/devcldkai229/glitch/services/identity/internal/application/createblock"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getonboarding"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getpreferences"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getuserstatus"
	"github.com/devcldkai229/glitch/services/identity/internal/application/handleavailability"
	"github.com/devcldkai229/glitch/services/identity/internal/application/interests"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listblocks"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listsessions"
	"github.com/devcldkai229/glitch/services/identity/internal/application/provision"
	"github.com/devcldkai229/glitch/services/identity/internal/application/requestdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resolvebatch"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resolvebyoidc"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/unblock"
	"github.com/devcldkai229/glitch/services/identity/internal/application/updatepreferences"
	"github.com/devcldkai229/glitch/services/identity/internal/application/updateprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/google/uuid"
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
	Bio         *string `json:"bio"`
	Locale      *string `json:"locale"`
	Timezone    *string `json:"timezone"`
	Visibility  *string `json:"profile_visibility"`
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
			Bio:         req.Bio,
			Locale:      req.Locale,
			Timezone:    req.Timezone,
			Visibility:  req.Visibility,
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

func handleHandleAvailability(h *handleavailability.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		available, err := h.Handle(r.Context(), r.URL.Query().Get("handle"))
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"available": available})
	}
}

func handleGetByID(h *getprofile.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid user id")
			return
		}
		profile, err := h.ByID(r.Context(), getprofile.Viewer{Issuer: p.Issuer, Subject: p.Subject}, id)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toProfileView(profile))
	}
}

// handleUserAvatar signs the uploaded avatar of any user the viewer may see.
// A locked (private) profile still shows its avatar; a blocked viewer gets 404.
func handleUserAvatar(profiles *getprofile.Handler, h *avatar.AccessHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if profiles == nil || h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "object storage not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid user id")
			return
		}
		v, err := profiles.ByID(r.Context(), getprofile.Viewer{Issuer: p.Issuer, Subject: p.Subject}, id)
		if err != nil {
			writeAppError(w, err)
			return
		}
		out, err := h.Sign(r.Context(), v.Profile)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"url": out.URL, "expires_in": out.ExpiresIn})
	}
}

func handleGetByHandle(h *getprofile.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		profile, err := h.ByHandle(r.Context(), getprofile.Viewer{Issuer: p.Issuer, Subject: p.Subject}, r.PathValue("handle"))
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toProfileView(profile))
	}
}

type provisionRequest struct {
	OIDCIssuer      string `json:"oidc_issuer"`
	OIDCSubject     string `json:"oidc_subject"`
	PreferredHandle string `json:"preferred_handle"`
}

func handleProvision(h *provision.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		var req provisionRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		profile, err := h.Handle(r.Context(), provision.Input{
			OIDCIssuer:      req.OIDCIssuer,
			OIDCSubject:     req.OIDCSubject,
			PreferredHandle: req.PreferredHandle,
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

type preferencesResponse struct {
	AllowDM               bool    `json:"allow_dm"`
	AllowMentions         bool    `json:"allow_mentions"`
	AllowDiscovery        bool    `json:"allow_discovery"`
	AllowBehaviorTracking bool    `json:"allow_behavior_tracking"`
	AllowAIFeatures       bool    `json:"allow_ai_features"`
	AllowModelTraining    bool    `json:"allow_model_training"`
	SafetyFilterLevel     int16   `json:"safety_filter_level"`
	NotifyPush            bool    `json:"notify_push"`
	NotifyEmail           bool    `json:"notify_email"`
	DigestFrequency       string  `json:"digest_frequency"`
	PrivacyPolicyVersion  *string `json:"privacy_policy_version,omitempty"`
	ConsentUpdatedAt      *string `json:"consent_updated_at,omitempty"`
	Version               int64   `json:"version"`
}

func toPreferencesResponse(p userprofile.Preferences) preferencesResponse {
	var consent *string
	if p.ConsentUpdatedAt != nil {
		s := p.ConsentUpdatedAt.UTC().Format(time.RFC3339)
		consent = &s
	}
	return preferencesResponse{
		AllowDM:               p.AllowDM,
		AllowMentions:         p.AllowMentions,
		AllowDiscovery:        p.AllowDiscovery,
		AllowBehaviorTracking: p.AllowBehaviorTracking,
		AllowAIFeatures:       p.AllowAIFeatures,
		AllowModelTraining:    p.AllowModelTraining,
		SafetyFilterLevel:     p.SafetyFilterLevel,
		NotifyPush:            p.NotifyPush,
		NotifyEmail:           p.NotifyEmail,
		DigestFrequency:       string(p.DigestFrequency),
		PrivacyPolicyVersion:  p.PrivacyPolicyVersion,
		ConsentUpdatedAt:      consent,
		Version:               p.Version,
	}
}

func handleGetPreferences(h *getpreferences.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		prefs, err := h.Handle(r.Context(), getpreferences.Input{Issuer: p.Issuer, Subject: p.Subject})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toPreferencesResponse(prefs))
	}
}

type patchPreferencesRequest struct {
	Version               int64   `json:"version"`
	AllowDM               *bool   `json:"allow_dm"`
	AllowMentions         *bool   `json:"allow_mentions"`
	AllowDiscovery        *bool   `json:"allow_discovery"`
	AllowBehaviorTracking *bool   `json:"allow_behavior_tracking"`
	AllowAIFeatures       *bool   `json:"allow_ai_features"`
	AllowModelTraining    *bool   `json:"allow_model_training"`
	SafetyFilterLevel     *int16  `json:"safety_filter_level"`
	NotifyPush            *bool   `json:"notify_push"`
	NotifyEmail           *bool   `json:"notify_email"`
	DigestFrequency       *string `json:"digest_frequency"`
}

func handlePatchPreferences(h *updatepreferences.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		var req patchPreferencesRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		prefs, err := h.Handle(r.Context(), updatepreferences.Input{
			Issuer:                p.Issuer,
			Subject:               p.Subject,
			Version:               req.Version,
			AllowDM:               req.AllowDM,
			AllowMentions:         req.AllowMentions,
			AllowDiscovery:        req.AllowDiscovery,
			AllowBehaviorTracking: req.AllowBehaviorTracking,
			AllowAIFeatures:       req.AllowAIFeatures,
			AllowModelTraining:    req.AllowModelTraining,
			SafetyFilterLevel:     req.SafetyFilterLevel,
			NotifyPush:            req.NotifyPush,
			NotifyEmail:           req.NotifyEmail,
			DigestFrequency:       req.DigestFrequency,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toPreferencesResponse(prefs))
	}
}

func handleGetOnboarding(h *getonboarding.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		out, err := h.Handle(r.Context(), getonboarding.Input{Issuer: p.Issuer, Subject: p.Subject})
		if err != nil {
			writeAppError(w, err)
			return
		}
		body := map[string]any{
			"steps": map[string]any{
				"profile":   out.Steps.Profile,
				"avatar":    out.Steps.Avatar,
				"interests": out.Steps.Interests,
			},
			"interest_count": out.InterestCount,
			"can_complete":   out.CanComplete,
		}
		if out.CompletedAt != nil {
			body["completed_at"] = out.CompletedAt.UTC().Format(time.RFC3339)
		}
		writeJSON(w, http.StatusOK, body)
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
			"method":       out.Method,
		})
	}
}

type avatarCompleteRequest struct {
	ObjectKey string `json:"object_key"`
}

type diceBearRequest struct {
	Style string `json:"style"`
	Seed  string `json:"seed"`
}

func handleAvatarDiceBear(h *avatar.DiceBearHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		var req diceBearRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		profile, err := h.Handle(r.Context(), avatar.DiceBearInput{
			Issuer:  p.Issuer,
			Subject: p.Subject,
			Style:   req.Style,
			Seed:    req.Seed,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toMeResponse(profile))
	}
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
		errors.Is(err, provision.ErrForbidden),
		errors.Is(err, updateprofile.ErrForbidden),
		errors.Is(err, interests.ErrForbidden),
		errors.Is(err, completeonboarding.ErrForbidden),
		errors.Is(err, getonboarding.ErrForbidden),
		errors.Is(err, getpreferences.ErrForbidden),
		errors.Is(err, updatepreferences.ErrForbidden),
		errors.Is(err, createblock.ErrForbidden),
		errors.Is(err, listblocks.ErrForbidden),
		errors.Is(err, listsessions.ErrForbidden),
		errors.Is(err, requestdeletion.ErrForbidden),
		errors.Is(err, unblock.ErrForbidden),
		errors.Is(err, avatar.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "account is not allowed to access this resource")
	case errors.Is(err, syncprofile.ErrConflict),
		errors.Is(err, provision.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "could not allocate unique handle")
	case errors.Is(err, updatepreferences.ErrConflict),
		errors.Is(err, updateprofile.ErrConflict),
		errors.Is(err, avatar.ErrConflict),
		errors.Is(err, completeonboarding.ErrConflict):
		writeError(w, http.StatusConflict, "version_conflict", "resource was updated concurrently; reload and retry")
	case errors.Is(err, requestdeletion.ErrConflict):
		writeError(w, http.StatusConflict, "deletion_conflict", "an open deletion request already exists")
	case errors.Is(err, canceldeletion.ErrNotCancellable):
		writeError(w, http.StatusConflict, "deletion_in_progress", "account erasure already started")
	case errors.Is(err, requestdeletion.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "ownership check unavailable, try again")
	case errors.Is(err, requestdeletion.ErrIneligible):
		writeError(w, http.StatusConflict, "deletion_ineligible", "account is not eligible to request deletion")
	case errors.Is(err, updateprofile.ErrHandleTaken):
		writeError(w, http.StatusConflict, "handle_taken", "username is already taken")
	case errors.Is(err, updateprofile.ErrInvalidInput),
		errors.Is(err, interests.ErrInvalidInput),
		errors.Is(err, avatar.ErrInvalidInput),
		errors.Is(err, completeonboarding.ErrIncomplete),
		errors.Is(err, handleavailability.ErrInvalidInput),
		errors.Is(err, getprofile.ErrInvalidInput),
		errors.Is(err, provision.ErrInvalidInput),
		errors.Is(err, updatepreferences.ErrInvalidInput),
		errors.Is(err, createblock.ErrInvalidInput),
		errors.Is(err, listblocks.ErrInvalidInput),
		errors.Is(err, listsessions.ErrInvalidInput),
		errors.Is(err, requestdeletion.ErrInvalidInput),
		errors.Is(err, canceldeletion.ErrInvalidInput),
		errors.Is(err, getdeletion.ErrInvalidInput),
		errors.Is(err, resolvebatch.ErrInvalidInput),
		errors.Is(err, checkblocks.ErrInvalidInput),
		errors.Is(err, resolvebyoidc.ErrInvalidInput),
		errors.Is(err, getuserstatus.ErrInvalidInput),
		errors.Is(err, unblock.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid request")
	case errors.Is(err, interests.ErrUnknownTopic):
		writeError(w, http.StatusBadRequest, "unknown_topic", "one or more topic keys are not supported")
	case errors.Is(err, updateprofile.ErrNotFound),
		errors.Is(err, interests.ErrNotFound),
		errors.Is(err, completeonboarding.ErrNotFound),
		errors.Is(err, getonboarding.ErrNotFound),
		errors.Is(err, getpreferences.ErrNotFound),
		errors.Is(err, updatepreferences.ErrNotFound),
		errors.Is(err, createblock.ErrNotFound),
		errors.Is(err, listblocks.ErrNotFound),
		errors.Is(err, listsessions.ErrNotFound),
		errors.Is(err, requestdeletion.ErrNotFound),
		errors.Is(err, canceldeletion.ErrNotFound),
		errors.Is(err, getdeletion.ErrNotFound),
		errors.Is(err, getuserstatus.ErrNotFound),
		errors.Is(err, resolvebyoidc.ErrNotFound),
		errors.Is(err, unblock.ErrNotFound),
		errors.Is(err, avatar.ErrNotFound),
		errors.Is(err, getprofile.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "resource not found")
	case errors.Is(err, avatar.ErrObjectMissing):
		writeError(w, http.StatusBadRequest, "object_missing", "uploaded object not found")
	case errors.Is(err, avatar.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "object storage temporarily unavailable")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
	}
}

// toProfileView is another user's profile. A restricted (private, not a
// friend) view carries only the basics plus "restricted": true.
func toProfileView(v getprofile.View) any {
	if v.Self {
		return toMeResponse(v.Profile)
	}
	if !v.Restricted {
		// Another user's profile: no locale, timezone, last seen or
		// onboarding state (security review 2026-12-06).
		out := toMeResponse(v.Profile)
		out.Locale, out.Timezone, out.LastSeenAt, out.OnboardingCompletedAt = nil, nil, nil, nil
		return out
	}
	kind := string(v.AvatarKind)
	if kind == "" {
		kind = string(userprofile.AvatarKindNone)
	}
	return map[string]any{
		"id": v.ID.String(), "handle": v.Handle, "display_name": v.DisplayName, "status": string(v.Status),
		"profile_visibility": string(v.ProfileVisibility), "avatar_kind": kind, "avatar_style": v.AvatarStyle,
		"avatar_seed": v.AvatarSeed, "avatar_object_key": v.AvatarObjectKey, "restricted": true,
		"created_at": v.CreatedAt.UTC().Format(time.RFC3339),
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
