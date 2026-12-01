package flares

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

// Live engagement (GL-ADR-046): the host's gift goal, top supporters of a
// live, and the daily / weekly leaderboards. All of it derives from the
// gift rows of the ledger; refunded gifts never count.

const (
	MaxGoalTitle   = 60
	MaxGoalTarget  = 10_000_000
	MaxGoalItems   = 5
	MaxGoalItemQty = 100_000
	MaxSupporters  = 20
	MaxLeaderboard = 50
	// LeaderboardTTL bounds how stale a leaderboard may be (in-process cache).
	LeaderboardTTL = 30 * time.Second
)

// VN is the leaderboards' calendar: days start at 00:00 in Vietnam, weeks on Monday.
var VN = time.FixedZone("ICT", 7*3600)

// Period returns [from, to) of the day or week containing now, in VN time.
func Period(period string, now time.Time) (time.Time, time.Time, error) {
	t := now.In(VN)
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, VN)
	switch period {
	case "day":
		return day.UTC(), day.AddDate(0, 0, 1).UTC(), nil
	case "week":
		back := (int(day.Weekday()) + 6) % 7 // Monday = 0
		start := day.AddDate(0, 0, -back)
		return start.UTC(), start.AddDate(0, 0, 7).UTC(), nil
	}
	return time.Time{}, time.Time{}, fmt.Errorf("%w: period must be day or week", ErrInvalid)
}

// LiveBoard is what a live shows: the active goal (nil: none) and the top supporters.
type LiveBoard struct {
	Goal       *ports.Goal
	Supporters []ports.Supporter
}

// Engagement holds the ports and the leaderboard cache.
type Engagement struct {
	*Service
	Store ports.Engagement

	mu    sync.Mutex
	cache map[string]cachedBoard
}

type cachedBoard struct {
	at    time.Time
	items []ports.Supporter
}

// host answers whether me is the broadcast's host (Broadcast Control decides).
func (e *Engagement) policy(ctx context.Context, broadcast, me uuid.UUID) (ports.GiftPolicy, error) {
	pol, err := e.Broadcasts.GiftPolicy(ctx, broadcast, me)
	if err != nil {
		return pol, fail(err)
	}
	if !pol.MayWatch {
		return pol, ErrNotFound
	}
	return pol, nil
}

// Board: the goal and top supporters of a live the caller may watch.
func (e *Engagement) Board(ctx context.Context, p Principal, broadcast uuid.UUID, limit int) (LiveBoard, error) {
	me, err := e.actor(ctx, p)
	if err != nil {
		return LiveBoard{}, err
	}
	if _, err := e.policy(ctx, broadcast, me); err != nil {
		return LiveBoard{}, err
	}
	if limit < 1 || limit > MaxSupporters {
		limit = 10
	}
	var b LiveBoard
	g, err := e.Store.ActiveGoal(ctx, broadcast)
	switch {
	case err == nil:
		b.Goal = &g
	case !errors.Is(err, ports.ErrNotFound):
		return b, fail(err)
	}
	if b.Supporters, err = e.Store.Supporters(ctx, broadcast, limit); err != nil {
		return b, fail(err)
	}
	return b, nil
}

// GoalItemInput is "quantity of gift" in a goal.
type GoalItemInput struct {
	Gift     uuid.UUID
	Quantity int64
}

// SetGoal starts the host's goal on a live broadcast (replacing the active
// one): a Coin target (0 = none), up to MaxGoalItems gift targets, or both.
func (e *Engagement) SetGoal(ctx context.Context, p Principal, broadcast uuid.UUID, title string, target int64, items []GoalItemInput) (ports.Goal, error) {
	me, err := e.actor(ctx, p)
	if err != nil {
		return ports.Goal{}, err
	}
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > MaxGoalTitle || strings.ContainsAny(title, "\x00\r\n") {
		return ports.Goal{}, fmt.Errorf("%w: goal title is 1..%d characters on one line", ErrInvalid, MaxGoalTitle)
	}
	if target < 0 || target > MaxGoalTarget {
		return ports.Goal{}, fmt.Errorf("%w: goal target is 1..%d Coins", ErrInvalid, MaxGoalTarget)
	}
	if len(items) > MaxGoalItems {
		return ports.Goal{}, fmt.Errorf("%w: at most %d gifts in a goal", ErrInvalid, MaxGoalItems)
	}
	if target == 0 && len(items) == 0 {
		return ports.Goal{}, fmt.Errorf("%w: a goal needs Coins or gifts", ErrInvalid)
	}
	parts := make([]ports.GoalItem, 0, len(items))
	seen := map[uuid.UUID]bool{}
	for _, it := range items {
		if it.Gift == uuid.Nil || seen[it.Gift] || it.Quantity < 1 || it.Quantity > MaxGoalItemQty {
			return ports.Goal{}, fmt.Errorf("%w: each gift once, 1..%d of it", ErrInvalid, MaxGoalItemQty)
		}
		seen[it.Gift] = true
		parts = append(parts, ports.GoalItem{GiftID: it.Gift, Quantity: it.Quantity})
	}
	pol, err := e.policy(ctx, broadcast, me)
	if err != nil {
		return ports.Goal{}, err
	}
	if pol.HostID != me {
		return ports.Goal{}, ErrNotFound // only the host; others learn nothing
	}
	if !pol.Live {
		return ports.Goal{}, ErrNotLive
	}
	g, err := e.Store.SetGoal(ctx, ports.Goal{ID: uuid.Must(uuid.NewV7()), BroadcastID: broadcast, HostID: me, Title: title, Target: target, Items: parts}, e.now())
	if errors.Is(err, ports.ErrGoalGift) {
		return g, fmt.Errorf("%w: a goal gift is not offered", ErrInvalid)
	}
	return g, fail(err)
}

// EndGoal ends the host's active goal (no-op when none).
func (e *Engagement) EndGoal(ctx context.Context, p Principal, broadcast uuid.UUID) error {
	me, err := e.actor(ctx, p)
	if err != nil {
		return err
	}
	pol, err := e.policy(ctx, broadcast, me)
	if err != nil {
		return err
	}
	if pol.HostID != me {
		return ErrNotFound
	}
	_, err = e.Store.EndGoal(ctx, broadcast, e.now())
	return fail(err)
}

// Leaderboard ranks creators (coins received) or supporters (coins sent) in
// the current VN day or week. Cached per window for LeaderboardTTL.
func (e *Engagement) Leaderboard(ctx context.Context, p Principal, period, side string, limit int) ([]ports.Supporter, time.Time, time.Time, error) {
	if _, err := e.actor(ctx, p); err != nil {
		return nil, time.Time{}, time.Time{}, err
	}
	var col string
	switch side {
	case "creators":
		col = "RECEIVED"
	case "supporters":
		col = "SENT"
	default:
		return nil, time.Time{}, time.Time{}, fmt.Errorf("%w: side must be creators or supporters", ErrInvalid)
	}
	now := e.now()
	from, to, err := Period(period, now)
	if err != nil {
		return nil, from, to, err
	}
	if limit < 1 || limit > MaxLeaderboard {
		limit = 20
	}
	key := fmt.Sprintf("%s|%s|%d", col, from.Format(time.RFC3339), limit)
	e.mu.Lock()
	if c, ok := e.cache[key]; ok && now.Sub(c.at) < LeaderboardTTL {
		e.mu.Unlock()
		return c.items, from, to, nil
	}
	e.mu.Unlock()
	items, err := e.Store.Leaderboard(ctx, col, from, to, limit)
	if err != nil {
		return nil, from, to, fail(err)
	}
	e.mu.Lock()
	if e.cache == nil || len(e.cache) > 64 {
		e.cache = map[string]cachedBoard{}
	}
	e.cache[key] = cachedBoard{at: now, items: items}
	e.mu.Unlock()
	return items, from, to, nil
}
