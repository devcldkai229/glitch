// Package thread serves #13–#15 and #17. Replies (#16) go through sendmessage
// so a thread reply shares the channel seq, dedup, limits and outbox path.
package thread

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/thread"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

const (
	maxNameRunes      = 160
	defaultListLimit  = 20
	maxListLimit      = 50
	defaultReplyLimit = 50
	maxReplyLimit     = 100
)

// Handler bundles the thread use cases; fields are ports.
type Handler struct {
	Users    ports.UserResolver
	Authz    ports.AuthzChecker
	Threads  ports.ThreadRepository
	Messages ports.MessageRepository
	Now      func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now().UTC()
}

// normalizeName trims; empty means "no name". Over 160 runes is invalid.
func normalizeName(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	name := strings.TrimSpace(*raw)
	if name == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(name) > maxNameRunes || !utf8.ValidString(name) {
		return nil, apperrors.ErrInvalidInput
	}
	return &name, nil
}

// CreateInput is #13.
type CreateInput struct {
	Issuer        string
	Subject       string
	ChannelID     uuid.UUID
	RootMessageID uuid.UUID
	Name          *string
}

// Create opens a thread on a root message; an existing thread is returned with created=false.
func (h *Handler) Create(ctx context.Context, in CreateInput) (ports.Thread, bool, error) {
	if in.ChannelID == uuid.Nil || in.RootMessageID == uuid.Nil {
		return ports.Thread{}, false, apperrors.ErrInvalidInput
	}
	name, err := normalizeName(in.Name)
	if err != nil {
		return ports.Thread{}, false, err
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return ports.Thread{}, false, err
	}
	az, err := access.Channel(ctx, h.Authz, userID, in.ChannelID, "VIEW_CHANNEL", "CREATE_THREADS")
	if err != nil {
		return ports.Thread{}, false, err
	}
	t, created, err := h.Threads.CreateThread(ctx, ports.CreateThreadInput{
		ThreadID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()),
		CommunityID: az.CommunityID, ChannelID: in.ChannelID, RootMessageID: in.RootMessageID,
		UserID: userID, Name: name, Now: h.now(),
	})
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return ports.Thread{}, false, apperrors.ErrNotFound
	case errors.Is(err, ports.ErrNotThreadable):
		return ports.Thread{}, false, apperrors.ErrNotThreadable
	case err != nil:
		return ports.Thread{}, false, err
	}
	return t, created, nil
}

// ListInput is #14.
type ListInput struct {
	Issuer    string
	Subject   string
	ChannelID uuid.UUID
	State     string // default OPEN
	Cursor    string // opaque, from NextCursor
	Limit     int
}

// ListPage is newest-activity first.
type ListPage struct {
	Items      []ports.Thread
	NextCursor string
}

// List pages threads of a channel by last activity (keyset, MX-5).
func (h *Handler) List(ctx context.Context, in ListInput) (ListPage, error) {
	if in.ChannelID == uuid.Nil {
		return ListPage{}, apperrors.ErrInvalidInput
	}
	state := thread.State(strings.ToUpper(strings.TrimSpace(in.State)))
	if state == "" {
		state = thread.StateOpen
	}
	if !state.Valid() {
		return ListPage{}, apperrors.ErrInvalidInput
	}
	after, err := decodeCursor(in.Cursor)
	if err != nil {
		return ListPage{}, apperrors.ErrInvalidInput
	}
	limit := in.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return ListPage{}, err
	}
	if _, err := access.Channel(ctx, h.Authz, userID, in.ChannelID, "VIEW_CHANNEL", "READ_HISTORY"); err != nil {
		return ListPage{}, err
	}
	rows, err := h.Threads.ListThreads(ctx, in.ChannelID, string(state), after, limit+1)
	if err != nil {
		return ListPage{}, err
	}
	page := ListPage{Items: rows}
	if len(rows) > limit {
		page.Items = rows[:limit]
		last := page.Items[limit-1]
		page.NextCursor = encodeCursor(ports.ThreadCursor{UpdatedAt: last.UpdatedAt, ID: last.ID})
	}
	return page, nil
}

// RepliesInput is #15.
type RepliesInput struct {
	Issuer   string
	Subject  string
	ThreadID uuid.UUID
	AfterSeq int64
	Limit    int
}

// RepliesPage is oldest first (a thread reads top to bottom).
type RepliesPage struct {
	Thread  ports.Thread
	Items   []ports.MessageDTO
	HasMore bool
}

// Replies loads the thread and replies in one round trip, then authorizes on
// the parent channel; a denied caller learns nothing (404, data discarded).
func (h *Handler) Replies(ctx context.Context, in RepliesInput) (RepliesPage, error) {
	if in.ThreadID == uuid.Nil || in.AfterSeq < 0 {
		return RepliesPage{}, apperrors.ErrInvalidInput
	}
	limit := in.Limit
	if limit <= 0 {
		limit = defaultReplyLimit
	}
	if limit > maxReplyLimit {
		limit = maxReplyLimit
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return RepliesPage{}, err
	}
	t, msgs, err := h.Threads.ListReplies(ctx, in.ThreadID, in.AfterSeq, limit+1)
	if errors.Is(err, ports.ErrNotFound) {
		return RepliesPage{}, apperrors.ErrNotFound
	}
	if err != nil {
		return RepliesPage{}, err
	}
	az, err := access.Channel(ctx, h.Authz, userID, t.ChannelID, "VIEW_CHANNEL", "READ_HISTORY")
	if err != nil {
		return RepliesPage{}, err
	}
	if az.CommunityID != t.CommunityID {
		return RepliesPage{}, apperrors.ErrNotFound
	}
	page := RepliesPage{Thread: t}
	if len(msgs) > limit {
		msgs, page.HasMore = msgs[:limit], true
	}
	if page.Items, err = h.Messages.Enrich(ctx, userID, msgs); err != nil {
		return RepliesPage{}, err
	}
	access.RedactModerated(ctx, h.Authz, userID, page.Items)
	if page.Items == nil {
		page.Items = []ports.MessageDTO{}
	}
	return page, nil
}

// UpdateInput is #17. Nil fields are unchanged; Name "" clears the name.
type UpdateInput struct {
	Issuer          string
	Subject         string
	ThreadID        uuid.UUID
	ExpectedVersion int64
	Name            *string
	State           *string
}

// Update renames or changes state. The creator may rename and archive their
// own thread; locking, reopening and changes to others' threads need MANAGE_THREADS.
func (h *Handler) Update(ctx context.Context, in UpdateInput) (ports.Thread, error) {
	if in.ThreadID == uuid.Nil || in.ExpectedVersion < 1 || (in.Name == nil && in.State == nil) {
		return ports.Thread{}, apperrors.ErrInvalidInput
	}
	upd := ports.UpdateThreadInput{
		ThreadID: in.ThreadID, OutboxEventID: uuid.Must(uuid.NewV7()),
		ExpectedVersion: in.ExpectedVersion, Now: h.now(),
	}
	if in.Name != nil {
		name, err := normalizeName(in.Name)
		if err != nil {
			return ports.Thread{}, err
		}
		upd.Name, upd.ClearName = name, name == nil
	}
	var state thread.State
	if in.State != nil {
		state = thread.State(strings.ToUpper(strings.TrimSpace(*in.State)))
		if !state.Valid() {
			return ports.Thread{}, apperrors.ErrInvalidInput
		}
		s := string(state)
		upd.State = &s
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return ports.Thread{}, err
	}
	t, err := h.Threads.GetThread(ctx, in.ThreadID)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.Thread{}, apperrors.ErrNotFound
	}
	if err != nil {
		return ports.Thread{}, err
	}
	az, err := access.Channel(ctx, h.Authz, userID, t.ChannelID, "VIEW_CHANNEL")
	if err != nil {
		return ports.Thread{}, err
	}
	if az.CommunityID != t.CommunityID {
		return ports.Thread{}, apperrors.ErrNotFound
	}
	creatorOnly := t.CreatedBy == userID && (upd.State == nil || state == thread.StateArchived)
	if !creatorOnly {
		mod, err := h.Authz.Check(ctx, userID, t.ChannelID, []string{"VIEW_CHANNEL", "MANAGE_THREADS"})
		if err != nil {
			return ports.Thread{}, access.MapAuthzErr(err)
		}
		if !mod.Allowed {
			return ports.Thread{}, apperrors.ErrForbidden
		}
	}
	out, err := h.Threads.UpdateThread(ctx, upd)
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return ports.Thread{}, apperrors.ErrNotFound
	case errors.Is(err, ports.ErrConflict):
		return ports.Thread{}, apperrors.ErrVersionConflict
	case err != nil:
		return ports.Thread{}, err
	}
	return out, nil
}

// Cursor: base64url("<unix nanos>|<uuid>"), opaque to clients.
func encodeCursor(c ports.ThreadCursor) string {
	raw := strconv.FormatInt(c.UpdatedAt.UnixNano(), 10) + "|" + c.ID.String()
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(s string) (*ports.ThreadCursor, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	ts, id, ok := strings.Cut(string(b), "|")
	if !ok {
		return nil, errors.New("thread: bad cursor")
	}
	nanos, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return nil, err
	}
	uid, err := uuid.Parse(id)
	if err != nil {
		return nil, err
	}
	return &ports.ThreadCursor{UpdatedAt: time.Unix(0, nanos).UTC(), ID: uid}, nil
}
