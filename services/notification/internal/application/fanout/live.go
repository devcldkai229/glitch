package fanout

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/notification/internal/domain/notification"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/preference"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
)

// Live notification limits.
const (
	// LiveStaleAfter: a "went live" older than this is not worth a bell row
	// (a relay catching up on old outbox rows must not page anyone).
	LiveStaleAfter = 15 * time.Minute
	// LiveExpiresAfter: the row auto-expires; a live broadcast is short-lived news.
	LiveExpiresAfter = 24 * time.Hour
	// MaxLiveFriends bounds the fan-out of one event.
	MaxLiveFriends = 5000
)

// liveStarted tells the host's accepted friends that a PUBLIC broadcast went
// live (GL-ADR-040). Audience-limited broadcasts are not announced here: a
// friend who may not watch must not learn it exists. Blocks and activity
// preferences apply; one row per (friend, event) — redelivery inserts nothing.
func (h *Handler) liveStarted(ctx context.Context, env Envelope) (Result, error) {
	if h.Friends == nil {
		return Result{Skipped: true}, nil
	}
	var p struct {
		BroadcastID string `json:"broadcast_id"`
		HostUserID  string `json:"host_user_id"`
		Title       string `json:"title"`
		Audience    string `json:"audience"`
		OriginType  string `json:"origin_type"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		return Result{}, fmt.Errorf("%w: payload: %v", ErrPoison, err)
	}
	bid, host := optID(p.BroadcastID), optID(p.HostUserID)
	if bid == nil || host == nil {
		return Result{}, fmt.Errorf("%w: broadcast.started ids", ErrPoison)
	}
	if p.Audience != "PUBLIC" {
		return Result{Skipped: true}, nil
	}
	if at, err := time.Parse(time.RFC3339Nano, env.OccurredAt); err == nil && h.now().Sub(at) > LiveStaleAfter {
		return Result{Skipped: true}, nil
	}
	var friends []uuid.UUID
	cursor := ""
	for {
		page, next, err := h.Friends.FriendIDs(ctx, *host, cursor)
		if err != nil {
			return Result{}, err
		}
		friends = append(friends, page...)
		if next == "" || len(friends) >= MaxLiveFriends {
			break
		}
		cursor = next
	}
	if len(friends) == 0 {
		return Result{}, nil
	}
	blocked, err := h.Blocks.Blocked(ctx, *host, friends)
	if err != nil {
		return Result{}, err
	}
	prefs, err := h.Prefs.ForRecipients(ctx, friends, nil, nil)
	if err != nil {
		return Result{}, err
	}
	now := h.now()
	objectType, title, expires := "broadcast", p.Title, now.Add(LiveExpiresAfter)
	rows := make([]ports.NewNotification, 0, len(friends))
	for _, f := range friends {
		if f == *host || blocked[f] || !preference.Resolve(prefs, f, uuid.Nil, uuid.Nil, now).AllowsActivity(false) {
			continue
		}
		rows = append(rows, ports.NewNotification{
			ID: uuid.Must(uuid.NewV7()), RecipientID: f, SourceEventID: uuid.MustParse(env.EventID),
			Type: notification.TypeLiveStarted, ActorID: host, ObjectType: &objectType, ObjectID: bid, Title: &title,
			ExpiresAt: &expires,
		})
	}
	if len(rows) == 0 {
		return Result{}, nil
	}
	inserted, err := h.Store.Insert(ctx, rows, now)
	if err != nil {
		return Result{}, err
	}
	return Result{Inserted: inserted}, nil
}
