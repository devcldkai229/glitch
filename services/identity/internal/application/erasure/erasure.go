// Package erasure coordinates the account erasure saga (DELETION.md):
// due requests start (identity.user.deletion_started), each owning service
// erases the user's data and answers <service>.user_erasure_completed, and
// the last answer finalises the profile as DELETED.
package erasure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Store is the saga persistence (postgres.DeletionRepo).
type Store interface {
	ClaimDue(ctx context.Context, owner string, now time.Time, lease time.Duration, limit int) ([]postgres.DueDeletion, error)
	Start(ctx context.Context, d postgres.DueDeletion, owner string, now time.Time) (bool, error)
	ReemitStale(ctx context.Context, now time.Time, every time.Duration, maxAttempts int) (int, int, error)
	CompleteStep(ctx context.Context, requestID uuid.UUID, service string, now time.Time) (bool, uuid.UUID, error)
}

// Profiles reads the profile before finalisation and drops its cache keys.
type Profiles interface {
	FindByID(ctx context.Context, id uuid.UUID) (userprofile.Profile, error)
}

// Evictor drops cached profile keys (cachedrepo.Profiles.EvictProfile).
type Evictor interface {
	EvictProfile(ctx context.Context, before userprofile.Profile)
}

// Processor runs the saga steps owned by Identity.
type Processor struct {
	Store    Store
	Profiles Profiles
	Evict    Evictor
	Owner    string
	Lease    time.Duration
	Batch    int
	// ReemitEvery re-publishes deletion_started while steps are pending;
	// MaxAttempts emissions later the request is FAILED for an operator.
	ReemitEvery time.Duration
	MaxAttempts int
	Now         func() time.Time
}

func (p *Processor) now() time.Time {
	if p.Now != nil {
		return p.Now().UTC()
	}
	return time.Now().UTC()
}

// StartDue claims due requests and starts each; returns how many started.
func (p *Processor) StartDue(ctx context.Context) (int, error) {
	lease := p.Lease
	if lease <= 0 {
		lease = 5 * time.Minute
	}
	due, err := p.Store.ClaimDue(ctx, p.Owner, p.now(), lease, p.Batch)
	if err != nil {
		return 0, err
	}
	started := 0
	for _, d := range due {
		ok, err := p.Store.Start(ctx, d, p.Owner, p.now())
		if err != nil {
			return started, fmt.Errorf("erasure: start %s: %w", d.ID, err)
		}
		if ok {
			started++
			obs.Logf(ctx, "erasure: started request %s", d.ID)
		}
	}
	return started, nil
}

// Reemit re-publishes stale requests and fails the hopeless ones.
func (p *Processor) Reemit(ctx context.Context) error {
	every, max := p.ReemitEvery, p.MaxAttempts
	if every <= 0 {
		every = time.Hour
	}
	if max <= 0 {
		max = 24
	}
	re, failed, err := p.Store.ReemitStale(ctx, p.now(), every, max)
	if err == nil && (re > 0 || failed > 0) {
		obs.Logf(ctx, "erasure: re-emitted %d, failed %d", re, failed)
	}
	return err
}

// completion is the payload of <service>.user_erasure_completed.
type completion struct {
	UserID    uuid.UUID `json:"user_id"`
	RequestID uuid.UUID `json:"request_id"`
	Service   string    `json:"service"`
}

// ErrIgnored marks messages that are not for this consumer (deleted from the queue).
var ErrIgnored = errors.New("erasure: not a completion event")

// HandleMessage processes one SQS body (a relay envelope, raw delivery).
// Idempotent: a replay after finalisation is a no-op.
func (p *Processor) HandleMessage(ctx context.Context, body []byte) error {
	var env struct {
		EventType string          `json:"event_type"`
		Payload   json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil // poison message: drop rather than redeliver forever
	}
	svc, ok := strings.CutSuffix(env.EventType, ".user_erasure_completed")
	if !ok {
		return nil
	}
	var c completion
	if err := json.Unmarshal(env.Payload, &c); err != nil || c.RequestID == uuid.Nil || c.UserID == uuid.Nil {
		return nil
	}
	if c.Service == "" {
		c.Service = svc
	}
	if c.Service != svc {
		return nil // a service may only confirm its own step
	}
	before, err := p.Profiles.FindByID(ctx, c.UserID)
	if err != nil && !errors.Is(err, postgres.ErrNotFound) {
		return err
	}
	finalized, _, err := p.Store.CompleteStep(ctx, c.RequestID, c.Service, p.now())
	if errors.Is(err, postgres.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if finalized {
		if p.Evict != nil {
			p.Evict.EvictProfile(ctx, before)
		}
		obs.Logf(ctx, "erasure: request %s completed", c.RequestID)
	}
	return nil
}
