// Package feed serves Home slices across many channels (GL-ADR-033): the
// newest announcements, recent images and busy threads. Channel ids come from
// the client (the BFF, from the Community home index), so every id is checked
// with Community #58 (VIEW_CHANNEL + READ_HISTORY); denied channels are
// silently dropped, exactly like read-states (#22).
package feed

import (
	"context"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// MaxChannels bounds one feed request.
const MaxChannels = 300

var readNeed = []string{"VIEW_CHANNEL", "READ_HISTORY"}

// Input is one feed request.
type Input struct {
	Issuer, Subject string
	ChannelIDs      []uuid.UUID
	Kinds           []string // latest | media | threads
	PerChannel      int
	SinceDays       int
}

// Result holds the requested slices.
type Result struct {
	Latest  []postgres.FeedMessage
	Media   []postgres.FeedMedia
	Threads []postgres.FeedThread
}

// Handler wires the ports.
type Handler struct {
	Users ports.UserResolver
	Authz ports.AuthzBatchChecker
	Repo  *postgres.FeedRepo
	Now   func() time.Time
}

// Handle returns the slices for the readable channels only.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if len(in.ChannelIDs) == 0 || len(in.ChannelIDs) > MaxChannels || len(in.Kinds) == 0 {
		return Result{}, apperrors.ErrInvalidInput
	}
	if in.PerChannel <= 0 || in.PerChannel > 5 {
		in.PerChannel = 3
	}
	if in.SinceDays <= 0 || in.SinceDays > 30 {
		in.SinceDays = 14
	}
	ids := make([]uuid.UUID, 0, len(in.ChannelIDs))
	seen := map[uuid.UUID]struct{}{}
	for _, id := range in.ChannelIDs {
		if id == uuid.Nil {
			return Result{}, apperrors.ErrInvalidInput
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return Result{}, err
	}
	allowed, err := h.Authz.CheckBatch(ctx, userID, ids, readNeed)
	if err != nil {
		return Result{}, access.MapAuthzErr(err)
	}
	readable := ids[:0]
	for _, id := range ids {
		if allowed[id] {
			readable = append(readable, id)
		}
	}
	var out Result
	if len(readable) == 0 {
		return out, nil
	}
	now := time.Now().UTC()
	if h.Now != nil {
		now = h.Now().UTC()
	}
	since := now.Add(-time.Duration(in.SinceDays) * 24 * time.Hour)
	for _, k := range in.Kinds {
		switch k {
		case "latest":
			if out.Latest, err = h.Repo.Latest(ctx, readable, in.PerChannel, since); err != nil {
				return Result{}, err
			}
		case "media":
			if out.Media, err = h.Repo.Media(ctx, readable, in.PerChannel, since); err != nil {
				return Result{}, err
			}
		case "threads":
			if out.Threads, err = h.Repo.Threads(ctx, readable, in.PerChannel, since); err != nil {
				return Result{}, err
			}
		default:
			return Result{}, apperrors.ErrInvalidInput
		}
	}
	return out, nil
}
