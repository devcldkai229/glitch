// Package cachedstore caches the two reads every page load makes: the
// unread count (#2, the bell) and badges (#3, the rail). Keys embed a
// per-user epoch; each committed write that changes a user's unread set
// bumps it right after the commit (Insert per recipient, mark read, hide,
// kick cleanup). Message edits/deletes and the janitor change previews or
// old rows, so they are left to the short TTL.
package cachedstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/platform/cachex"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
)

// CountTTL bounds staleness for writes that do not bump (edits, janitor).
const CountTTL = 30 * time.Second

func epochKey(uid uuid.UUID) string { return "n:{" + uid.String() + "}:ep" }

// Store decorates ports.Store.
type Store struct {
	ports.Store
	Cache *cachex.Cache
}

var _ ports.Store = (*Store)(nil)

func (s *Store) bump(ctx context.Context, users ...uuid.UUID) {
	seen := map[uuid.UUID]bool{}
	for _, u := range users {
		if u != uuid.Nil && !seen[u] {
			seen[u] = true
			// Best effort: a failed bump leaves at most CountTTL of staleness.
			_ = s.Cache.Bump(ctx, epochKey(u))
		}
	}
}

// UnreadCount is cached per user epoch.
func (s *Store) UnreadCount(ctx context.Context, userID uuid.UUID, capAt int) (int, error) {
	ep, verr := s.Cache.Version(ctx, epochKey(userID))
	key := fmt.Sprintf("n:{%s}:e%d:unread:%d", userID, ep, capAt)
	return cachex.Get(ctx, s.Cache, key, cachex.Options{Bypass: verr != nil, TTL: CountTTL, NegativeTTL: -1},
		func(ctx context.Context) (int, error) { return s.Store.UnreadCount(ctx, userID, capAt) })
}

// Badges is cached per user epoch and community filter.
func (s *Store) Badges(ctx context.Context, userID uuid.UUID, communityIDs []uuid.UUID) ([]ports.Badge, error) {
	ids := make([]string, len(communityIDs))
	for i, c := range communityIDs {
		ids[i] = c.String()
	}
	sort.Strings(ids)
	sum := sha256.Sum256([]byte(strings.Join(ids, ",")))
	ep, verr := s.Cache.Version(ctx, epochKey(userID))
	key := fmt.Sprintf("n:{%s}:e%d:badges:%s", userID, ep, hex.EncodeToString(sum[:8]))
	return cachex.Get(ctx, s.Cache, key, cachex.Options{Bypass: verr != nil, TTL: CountTTL, NegativeTTL: -1},
		func(ctx context.Context) ([]ports.Badge, error) { return s.Store.Badges(ctx, userID, communityIDs) })
}

// Insert bumps every recipient that actually got a row.
func (s *Store) Insert(ctx context.Context, rows []ports.NewNotification, now time.Time) ([]ports.Item, error) {
	items, err := s.Store.Insert(ctx, rows, now)
	if err != nil || len(items) == 0 {
		return items, err
	}
	inserted := make(map[uuid.UUID]bool, len(items))
	for _, it := range items {
		inserted[it.ID] = true
	}
	var users []uuid.UUID
	for _, r := range rows {
		if inserted[r.ID] {
			users = append(users, r.RecipientID)
		}
	}
	s.bump(ctx, users...)
	return items, nil
}

// MarkRead bumps the reader.
func (s *Store) MarkRead(ctx context.Context, userID, id uuid.UUID, now time.Time) (ports.Item, bool, error) {
	it, changed, err := s.Store.MarkRead(ctx, userID, id, now)
	if err == nil && changed {
		s.bump(ctx, userID)
	}
	return it, changed, err
}

// MarkReadMany bumps the reader.
func (s *Store) MarkReadMany(ctx context.Context, userID uuid.UUID, f ports.ReadFilter, now time.Time) (int64, error) {
	n, err := s.Store.MarkReadMany(ctx, userID, f, now)
	if err == nil && n > 0 {
		s.bump(ctx, userID)
	}
	return n, err
}

// Hide bumps the owner.
func (s *Store) Hide(ctx context.Context, userID, id uuid.UUID, now time.Time) error {
	err := s.Store.Hide(ctx, userID, id, now)
	if err == nil {
		s.bump(ctx, userID)
	}
	return err
}

// CancelMemberMessages bumps the removed member.
func (s *Store) CancelMemberMessages(ctx context.Context, userID, communityID uuid.UUID, now time.Time) (int64, error) {
	n, err := s.Store.CancelMemberMessages(ctx, userID, communityID, now)
	if err == nil && n > 0 {
		s.bump(ctx, userID)
	}
	return n, err
}
