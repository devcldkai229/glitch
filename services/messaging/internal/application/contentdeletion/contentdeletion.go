// Package contentdeletion serves #28 POST /internal/v1/users/{uid}/content-deletion,
// called by Identity's account-deletion workflow. Each call tombstones one
// batch of the user's messages (delete_reason ACCOUNT_DELETION: body, revision
// bodies and pins removed, attachments queued for object purge, one
// message.deleted event each) and deletes their read cursors. The caller
// repeats with next_cursor until done=true; every batch is idempotent.
//
// Reactions keep the user id (they carry no content; Identity renders the
// account as deleted). See messaging-api-plan §3.7.
package contentdeletion

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

const (
	// DefaultLimit and MaxLimit bound one batch (one statement, one event per message).
	DefaultLimit = 200
	MaxLimit     = 500
)

// Deleter is the #28 store.
type Deleter interface {
	DeleteAuthorContent(ctx context.Context, in ports.ContentDeletionInput) (ports.ContentDeletionResult, error)
}

// Input is one batch request.
type Input struct {
	UserID uuid.UUID
	Cursor string
	Limit  int
}

// Result is one batch outcome.
type Result struct {
	Tombstoned int
	Done       bool
	NextCursor string
}

// Handler answers #28.
type Handler struct {
	Repo Deleter
	Now  func() time.Time
}

// Handle tombstones one batch.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.UserID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	limit := in.Limit
	if limit == 0 {
		limit = DefaultLimit
	}
	if limit < 0 || limit > MaxLimit {
		return Result{}, apperrors.ErrInvalidInput
	}
	after, err := DecodeCursor(in.Cursor)
	if err != nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	now := time.Now().UTC()
	if h.Now != nil {
		now = h.Now().UTC()
	}
	eventIDs := make([]uuid.UUID, limit)
	for i := range eventIDs {
		eventIDs[i] = uuid.Must(uuid.NewV7())
	}
	res, err := h.Repo.DeleteAuthorContent(ctx, ports.ContentDeletionInput{
		UserID: in.UserID, After: after, Limit: limit, EventIDs: eventIDs, Now: now,
	})
	if err != nil {
		return Result{}, fmt.Errorf("contentdeletion: batch: %w", err)
	}
	out := Result{Tombstoned: res.Tombstoned, Done: res.Done}
	if !res.Done && res.Next != nil {
		out.NextCursor = EncodeCursor(*res.Next)
	}
	return out, nil
}

// EncodeCursor makes the opaque keyset cursor "<unix-nanos>.<uuid>".
func EncodeCursor(c ports.AuthorCursor) string {
	raw := fmt.Sprintf("%d.%s", c.CreatedAt.UnixNano(), c.ID)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// DecodeCursor parses EncodeCursor output; "" is the first page.
func DecodeCursor(s string) (*ports.AuthorCursor, error) {
	if s == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	ts, id, ok := strings.Cut(string(raw), ".")
	if !ok {
		return nil, fmt.Errorf("contentdeletion: bad cursor")
	}
	var nanos int64
	if _, err := fmt.Sscan(ts, &nanos); err != nil {
		return nil, err
	}
	uid, err := uuid.Parse(id)
	if err != nil {
		return nil, err
	}
	return &ports.AuthorCursor{CreatedAt: time.Unix(0, nanos).UTC(), ID: uid}, nil
}
