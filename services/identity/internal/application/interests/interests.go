package interests

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

const MaxExplicitInterests = 20

var (
	ErrInvalidInput = errors.New("interests: invalid input")
	ErrUnknownTopic = errors.New("interests: unknown topic")
	ErrNotFound     = errors.New("interests: profile not found")
	ErrForbidden    = errors.New("interests: forbidden")
)

// ListTopicsHandler returns the active topic catalog.
type ListTopicsHandler struct {
	Interests ports.InterestRepository
}

func (h *ListTopicsHandler) Handle(ctx context.Context) ([]userprofile.TopicCatalogEntry, error) {
	return h.Interests.ListActiveTopics(ctx)
}

// GetHandler returns explicit interests for the principal.
type GetHandler struct {
	Profiles  ports.ProfileRepository
	Interests ports.InterestRepository
}

type GetInput struct {
	Issuer  string
	Subject string
}

func (h *GetHandler) Handle(ctx context.Context, in GetInput) ([]userprofile.TopicInterest, error) {
	p, err := h.Profiles.FindByOIDC(ctx, in.Issuer, in.Subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if p.Status != userprofile.UserStatusActive {
		return nil, ErrForbidden
	}
	return h.Interests.ListExplicitByUser(ctx, p.ID)
}

// PutHandler replaces EXPLICIT interests atomically.
type PutHandler struct {
	Profiles  ports.ProfileRepository
	Interests ports.InterestRepository
	Now       func() time.Time
}

type PutInput struct {
	Issuer    string
	Subject   string
	TopicKeys []string
}

func (h *PutHandler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

func (h *PutHandler) Handle(ctx context.Context, in PutInput) ([]userprofile.TopicInterest, error) {
	p, err := h.Profiles.FindByOIDC(ctx, in.Issuer, in.Subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if p.Status != userprofile.UserStatusActive {
		return nil, ErrForbidden
	}

	// Dedupe while preserving order.
	seen := make(map[string]struct{}, len(in.TopicKeys))
	keys := make([]string, 0, len(in.TopicKeys))
	for _, k := range in.TopicKeys {
		if k == "" {
			return nil, ErrInvalidInput
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		keys = append(keys, k)
	}
	if len(keys) > MaxExplicitInterests {
		return nil, ErrInvalidInput
	}

	active, err := h.Interests.ActiveTopicKeys(ctx, keys)
	if err != nil {
		return nil, err
	}
	for _, k := range keys {
		if _, ok := active[k]; !ok {
			return nil, fmt.Errorf("%w: %s", ErrUnknownTopic, k)
		}
	}

	now := h.now()
	rows := make([]userprofile.TopicInterest, 0, len(keys))
	for _, k := range keys {
		id, err := uuid.NewV7()
		if err != nil {
			return nil, err
		}
		rows = append(rows, userprofile.TopicInterest{
			ID:         id,
			UserID:     p.ID,
			TopicKey:   k,
			Weight:     1,
			Source:     userprofile.InterestSourceExplicit,
			CapturedAt: now,
			CreatedAt:  now,
			UpdatedAt:  now,
			Version:    1,
		})
	}
	if err := h.Interests.ReplaceExplicit(ctx, p.ID, rows); err != nil {
		return nil, err
	}
	return rows, nil
}
