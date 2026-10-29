package updatepreferences

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

var (
	ErrNotFound     = errors.New("updatepreferences: not found")
	ErrForbidden    = errors.New("updatepreferences: forbidden")
	ErrInvalidInput = errors.New("updatepreferences: invalid input")
	ErrConflict     = errors.New("updatepreferences: version conflict")
)

// Input is a partial preferences update. Nil pointers mean "omit / unchanged".
type Input struct {
	Issuer                string
	Subject               string
	Version               int64 // required precondition
	AllowDM               *bool
	AllowMentions         *bool
	AllowDiscovery        *bool
	AllowBehaviorTracking *bool
	AllowAIFeatures       *bool
	AllowModelTraining    *bool
	SafetyFilterLevel     *int16
	NotifyPush            *bool
	NotifyEmail           *bool
	DigestFrequency       *string
}

// Handler applies allowlisted preference updates with optimistic concurrency.
type Handler struct {
	Profiles             ports.ProfileRepository
	Preferences          ports.PreferencesRepository
	PrivacyPolicyVersion string
	Now                  func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// Handle patches preferences for the OIDC principal.
func (h *Handler) Handle(ctx context.Context, in Input) (userprofile.Preferences, error) {
	if in.Issuer == "" || in.Subject == "" || in.Version < 1 {
		return userprofile.Preferences{}, ErrInvalidInput
	}
	profile, err := h.Profiles.FindByOIDCProjected(ctx, in.Issuer, in.Subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return userprofile.Preferences{}, ErrNotFound
		}
		return userprofile.Preferences{}, err
	}
	if profile.Status != userprofile.UserStatusActive {
		return userprofile.Preferences{}, ErrForbidden
	}

	prefs, err := h.Preferences.FindByUserID(ctx, profile.ID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			if err := h.Preferences.CreateDefaults(ctx, profile.ID); err != nil {
				return userprofile.Preferences{}, err
			}
			prefs, err = h.Preferences.FindByUserID(ctx, profile.ID)
			if err != nil {
				return userprofile.Preferences{}, err
			}
		} else {
			return userprofile.Preferences{}, err
		}
	}
	if prefs.Version != in.Version {
		return userprofile.Preferences{}, ErrConflict
	}

	beforeConsent := consentSnapshot(prefs)
	changed := false

	if in.AllowDM != nil {
		prefs.AllowDM = *in.AllowDM
		changed = true
	}
	if in.AllowMentions != nil {
		prefs.AllowMentions = *in.AllowMentions
		changed = true
	}
	if in.AllowDiscovery != nil {
		prefs.AllowDiscovery = *in.AllowDiscovery
		changed = true
	}
	if in.AllowBehaviorTracking != nil {
		prefs.AllowBehaviorTracking = *in.AllowBehaviorTracking
		changed = true
	}
	if in.AllowAIFeatures != nil {
		prefs.AllowAIFeatures = *in.AllowAIFeatures
		changed = true
	}
	if in.AllowModelTraining != nil {
		prefs.AllowModelTraining = *in.AllowModelTraining
		changed = true
	}
	if in.SafetyFilterLevel != nil {
		if *in.SafetyFilterLevel < 0 || *in.SafetyFilterLevel > 3 {
			return userprofile.Preferences{}, ErrInvalidInput
		}
		prefs.SafetyFilterLevel = *in.SafetyFilterLevel
		changed = true
	}
	if in.NotifyPush != nil {
		prefs.NotifyPush = *in.NotifyPush
		changed = true
	}
	if in.NotifyEmail != nil {
		prefs.NotifyEmail = *in.NotifyEmail
		changed = true
	}
	if in.DigestFrequency != nil {
		d := userprofile.DigestFrequency(strings.ToUpper(strings.TrimSpace(*in.DigestFrequency)))
		if !d.Valid() {
			return userprofile.Preferences{}, ErrInvalidInput
		}
		prefs.DigestFrequency = d
		changed = true
	}

	if !changed {
		return prefs, nil
	}

	now := h.now()
	prefs.UpdatedAt = now
	prefs.Version = prefs.Version + 1

	var outbox *ports.ConsentOutboxPayload
	afterConsent := consentSnapshot(prefs)
	if beforeConsent != afterConsent {
		policy := strings.TrimSpace(h.PrivacyPolicyVersion)
		if policy == "" {
			policy = "unspecified"
		}
		prefs.PrivacyPolicyVersion = &policy
		prefs.ConsentUpdatedAt = &now
		outbox = &ports.ConsentOutboxPayload{
			UserID:                prefs.UserID,
			AllowDiscovery:        prefs.AllowDiscovery,
			AllowBehaviorTracking: prefs.AllowBehaviorTracking,
			AllowAIFeatures:       prefs.AllowAIFeatures,
			AllowModelTraining:    prefs.AllowModelTraining,
			PrivacyPolicyVersion:  policy,
			Version:               prefs.Version,
		}
	}

	ok, err := h.Preferences.UpdateIfVersion(ctx, prefs, in.Version, outbox)
	if err != nil {
		return userprofile.Preferences{}, err
	}
	if !ok {
		return userprofile.Preferences{}, ErrConflict
	}
	return prefs, nil
}

type consentSnap struct {
	discovery, behavior, ai, training bool
}

func consentSnapshot(p userprofile.Preferences) consentSnap {
	return consentSnap{
		discovery: p.AllowDiscovery,
		behavior:  p.AllowBehaviorTracking,
		ai:        p.AllowAIFeatures,
		training:  p.AllowModelTraining,
	}
}
