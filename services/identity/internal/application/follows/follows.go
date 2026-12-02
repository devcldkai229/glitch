// Package follows serves one-way follows (GL-ADR-039): follow, approve a
// request to a private account, unfollow / decline / remove a follower, the
// lists, the relation to one user and the internal checks other services use
// (Publishing audiences and the Following feed).
//
// It is one package rather than one per verb because every handler shares
// the actor lookup and the block rule; each verb is still its own Handler.
package follows

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/follow"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var (
	ErrInvalidInput = errors.New("follows: invalid input")
	ErrNotFound     = errors.New("follows: not found")
	ErrForbidden    = errors.New("follows: forbidden")
	// ErrUnavailable: a block exists in either direction. One error for both
	// so the caller cannot learn who blocked whom.
	ErrUnavailable = errors.New("follows: unavailable")
	ErrTooMany     = errors.New("follows: too many pending requests")
)

const (
	// MaxPendingOutgoing caps open follow requests to private accounts.
	MaxPendingOutgoing = 200
	defaultLimit       = 20
	maxLimit           = 50
	// MaxCheckCandidates bounds one internal follows/check call.
	MaxCheckCandidates = 500
	// MaxFollowingPage bounds one internal following page.
	MaxFollowingPage = 1000
)

// Deps are the ports every handler uses.
type Deps struct {
	Profiles ports.ProfileRepository
	Follows  ports.FollowRepository
	Now      func() time.Time
}

func (d Deps) now() time.Time {
	if d.Now != nil {
		return d.Now().UTC()
	}
	return time.Now().UTC()
}

// actor resolves the verified principal to an ACTIVE profile.
func (d Deps) actor(ctx context.Context, iss, sub string) (userprofile.Profile, error) {
	if iss == "" || sub == "" {
		return userprofile.Profile{}, ErrInvalidInput
	}
	p, err := d.Profiles.FindByOIDCProjected(ctx, iss, sub)
	if errors.Is(err, postgres.ErrNotFound) {
		return userprofile.Profile{}, ErrNotFound
	}
	if err != nil {
		return userprofile.Profile{}, fmt.Errorf("follows: actor: %w", err)
	}
	if p.Status != userprofile.UserStatusActive {
		return userprofile.Profile{}, ErrForbidden
	}
	return p, nil
}

// Principal is the caller of a "me" operation.
type Principal struct{ Issuer, Subject string }

// ---- follow ---------------------------------------------------------------

// FollowInput names the target by id.
type FollowInput struct {
	Principal
	TargetUserID uuid.UUID
}

// FollowResult is the stored edge and what the call did.
type FollowResult struct {
	Follow  follow.Follow
	Outcome follow.Outcome
}

// FollowHandler follows a user (or asks to, when the account is private).
type FollowHandler struct{ Deps }

// Handle checks blocks and the cap, then writes edge + outbox.
func (h *FollowHandler) Handle(ctx context.Context, in FollowInput) (FollowResult, error) {
	if in.TargetUserID == uuid.Nil {
		return FollowResult{}, ErrInvalidInput
	}
	me, err := h.actor(ctx, in.Issuer, in.Subject)
	if err != nil {
		return FollowResult{}, err
	}
	if me.ID == in.TargetUserID {
		return FollowResult{}, ErrInvalidInput
	}
	facts, err := h.Follows.Facts(ctx, me.ID, in.TargetUserID)
	if err != nil {
		return FollowResult{}, fmt.Errorf("follows: facts: %w", err)
	}
	if !facts.FolloweeActive {
		return FollowResult{}, ErrNotFound
	}
	if facts.Blocked {
		return FollowResult{}, ErrUnavailable
	}
	state := follow.InitialState(facts.FolloweePrivate)
	if state == follow.StatePending {
		n, err := h.Follows.CountPending(ctx, me.ID, MaxPendingOutgoing)
		if err != nil {
			return FollowResult{}, fmt.Errorf("follows: count: %w", err)
		}
		if n >= MaxPendingOutgoing {
			if rel, err := h.Follows.Relation(ctx, me.ID, in.TargetUserID); err != nil || rel.Following == "" {
				return FollowResult{}, ErrTooMany
			}
		}
	}
	f, outcome, err := h.Follows.Follow(ctx, me.ID, in.TargetUserID, state, h.now())
	if err != nil {
		return FollowResult{}, fmt.Errorf("follows: follow: %w", err)
	}
	return FollowResult{Follow: f, Outcome: outcome}, nil
}

// ---- accept ---------------------------------------------------------------

// AcceptInput names the requester.
type AcceptInput struct {
	Principal
	FollowerID uuid.UUID
}

// AcceptHandler approves a follow request to the caller.
type AcceptHandler struct{ Deps }

// Handle turns the PENDING edge ACCEPTED (idempotent).
func (h *AcceptHandler) Handle(ctx context.Context, in AcceptInput) (follow.Follow, error) {
	if in.FollowerID == uuid.Nil {
		return follow.Follow{}, ErrInvalidInput
	}
	me, err := h.actor(ctx, in.Issuer, in.Subject)
	if err != nil {
		return follow.Follow{}, err
	}
	f, err := h.Follows.Accept(ctx, me.ID, in.FollowerID, h.now())
	if errors.Is(err, ports.ErrFollowNotFound) {
		return follow.Follow{}, ErrNotFound
	}
	if err != nil {
		return follow.Follow{}, fmt.Errorf("follows: accept: %w", err)
	}
	return f, nil
}

// ---- remove ---------------------------------------------------------------

// RemoveInput: Following=true unfollows (or cancels a request to) the user;
// Following=false removes them as a follower (or declines their request).
type RemoveInput struct {
	Principal
	OtherUserID uuid.UUID
	Following   bool
}

// RemoveHandler deletes one edge touching the caller.
type RemoveHandler struct{ Deps }

// Handle deletes the edge; ErrNotFound when there was none.
func (h *RemoveHandler) Handle(ctx context.Context, in RemoveInput) error {
	if in.OtherUserID == uuid.Nil {
		return ErrInvalidInput
	}
	me, err := h.actor(ctx, in.Issuer, in.Subject)
	if err != nil {
		return err
	}
	follower, followee := in.OtherUserID, me.ID
	if in.Following {
		follower, followee = me.ID, in.OtherUserID
	}
	_, err = h.Follows.Remove(ctx, follower, followee, me.ID, h.now())
	if errors.Is(err, ports.ErrFollowNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("follows: remove: %w", err)
	}
	return nil
}

// ---- list -----------------------------------------------------------------

// ListInput selects one of the caller's lists.
type ListInput struct {
	Principal
	List   string // followers (default) | following | requests | sent
	Limit  int
	Cursor string
}

// ListItem is one row with the other user's projected profile.
type ListItem struct {
	Follow  follow.Follow
	OtherID uuid.UUID
	User    userprofile.Profile // zero ID when the profile is gone
}

// ListResult is one page.
type ListResult struct {
	Items      []ListItem
	NextCursor string
}

type cursorPayload struct {
	UpdatedAt time.Time `json:"u"`
	OtherID   uuid.UUID `json:"o"`
}

func decodeCursor(s string) (*ports.FollowCursor, error) {
	if s == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	var c cursorPayload
	if err != nil || json.Unmarshal(raw, &c) != nil || c.OtherID == uuid.Nil || c.UpdatedAt.IsZero() {
		return nil, ErrInvalidInput
	}
	return &ports.FollowCursor{UpdatedAt: c.UpdatedAt, OtherID: c.OtherID}, nil
}

func encodeCursor(updatedAt time.Time, other uuid.UUID) string {
	raw, _ := json.Marshal(cursorPayload{UpdatedAt: updatedAt, OtherID: other})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func limitOf(n, def, max int) (int, error) {
	if n == 0 {
		return def, nil
	}
	if n < 1 || n > max {
		return 0, ErrInvalidInput
	}
	return n, nil
}

// ListHandler lists.
type ListHandler struct{ Deps }

// Handle returns one page (1 index range + 1 batched profile read).
func (h *ListHandler) Handle(ctx context.Context, in ListInput) (ListResult, error) {
	list := ports.FollowList(in.List)
	if in.List == "" {
		list = ports.FollowListFollowers
	}
	switch list {
	case ports.FollowListFollowers, ports.FollowListFollowing, ports.FollowListRequests, ports.FollowListSent:
	default:
		return ListResult{}, ErrInvalidInput
	}
	limit, err := limitOf(in.Limit, defaultLimit, maxLimit)
	if err != nil {
		return ListResult{}, err
	}
	cursor, err := decodeCursor(in.Cursor)
	if err != nil {
		return ListResult{}, err
	}
	me, err := h.actor(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ListResult{}, err
	}
	rows, err := h.Follows.List(ctx, me.ID, list, cursor, limit)
	if err != nil {
		return ListResult{}, fmt.Errorf("follows: list: %w", err)
	}
	ids := make([]uuid.UUID, len(rows))
	for i, f := range rows {
		ids[i] = f.FolloweeID
		if f.FolloweeID == me.ID {
			ids[i] = f.FollowerID
		}
	}
	profiles, err := h.Profiles.FindByIDsProjected(ctx, ids)
	if err != nil {
		return ListResult{}, fmt.Errorf("follows: profiles: %w", err)
	}
	byID := make(map[uuid.UUID]userprofile.Profile, len(profiles))
	for _, p := range profiles {
		byID[p.ID] = p
	}
	out := ListResult{Items: make([]ListItem, 0, len(rows))}
	for i, f := range rows {
		out.Items = append(out.Items, ListItem{Follow: f, OtherID: ids[i], User: byID[ids[i]]})
	}
	if len(rows) == limit {
		last := rows[len(rows)-1]
		out.NextCursor = encodeCursor(last.UpdatedAt, ids[len(ids)-1])
	}
	return out, nil
}

// ---- relation + stats -----------------------------------------------------

// RelationInput names the other user; zero OtherUserID reads the caller's own stats.
type RelationInput struct {
	Principal
	OtherUserID uuid.UUID
}

// RelationResult is the follow state both ways plus the other user's counters.
type RelationResult struct {
	Relation follow.Relation
	Stats    follow.Stats
}

// RelationHandler reads how the caller and another user follow each other.
type RelationHandler struct{ Deps }

// Handle reads relation and counters. A block shows as no relation; the
// counters stay visible (they are on the public profile header anyway).
func (h *RelationHandler) Handle(ctx context.Context, in RelationInput) (RelationResult, error) {
	me, err := h.actor(ctx, in.Issuer, in.Subject)
	if err != nil {
		return RelationResult{}, err
	}
	target := in.OtherUserID
	if target == uuid.Nil {
		target = me.ID
	}
	var out RelationResult
	if target != me.ID {
		if out.Relation, err = h.Follows.Relation(ctx, me.ID, target); err != nil {
			return RelationResult{}, fmt.Errorf("follows: relation: %w", err)
		}
	}
	if out.Stats, err = h.Follows.Stats(ctx, target); err != nil {
		return RelationResult{}, fmt.Errorf("follows: stats: %w", err)
	}
	return out, nil
}

// ---- internal -------------------------------------------------------------

// CheckInput: which of Candidates does Viewer follow (ACCEPTED, no block)?
type CheckInput struct {
	Viewer     uuid.UUID
	Candidates []uuid.UUID
}

// CheckHandler serves POST /internal/users/follows/check.
type CheckHandler struct{ Follows ports.FollowRepository }

// Handle dedupes and bounds the candidates, then filters them in one query.
func (h *CheckHandler) Handle(ctx context.Context, in CheckInput) ([]uuid.UUID, error) {
	if in.Viewer == uuid.Nil || len(in.Candidates) > MaxCheckCandidates {
		return nil, ErrInvalidInput
	}
	seen := make(map[uuid.UUID]struct{}, len(in.Candidates))
	ids := make([]uuid.UUID, 0, len(in.Candidates))
	for _, id := range in.Candidates {
		if id == uuid.Nil || id == in.Viewer {
			continue
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	out, err := h.Follows.Following(ctx, in.Viewer, ids)
	if err != nil {
		return nil, fmt.Errorf("follows: check: %w", err)
	}
	return out, nil
}

// FollowingInput pages the ids Viewer follows.
type FollowingInput struct {
	Viewer uuid.UUID
	Limit  int
	Cursor string
}

// FollowingResult is one page of followee ids, newest follow first.
type FollowingResult struct {
	UserIDs    []uuid.UUID
	NextCursor string
}

// FollowingHandler serves GET /internal/users/{id}/following.
type FollowingHandler struct{ Follows ports.FollowRepository }

// Handle reads one page.
func (h *FollowingHandler) Handle(ctx context.Context, in FollowingInput) (FollowingResult, error) {
	if in.Viewer == uuid.Nil {
		return FollowingResult{}, ErrInvalidInput
	}
	limit, err := limitOf(in.Limit, 200, MaxFollowingPage)
	if err != nil {
		return FollowingResult{}, err
	}
	cursor, err := decodeCursor(in.Cursor)
	if err != nil {
		return FollowingResult{}, err
	}
	rows, err := h.Follows.FollowingPage(ctx, in.Viewer, cursor, limit)
	if err != nil {
		return FollowingResult{}, fmt.Errorf("follows: following: %w", err)
	}
	out := FollowingResult{UserIDs: make([]uuid.UUID, len(rows))}
	for i, f := range rows {
		out.UserIDs[i] = f.FolloweeID
	}
	if len(rows) == limit {
		last := rows[len(rows)-1]
		out.NextCursor = encodeCursor(last.UpdatedAt, last.FolloweeID)
	}
	return out, nil
}
