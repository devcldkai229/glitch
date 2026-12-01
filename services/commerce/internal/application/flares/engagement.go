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

// Epoch starts the all-time window (before the first gift of GLITCH).
var Epoch = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

// Period returns [from, to) of the day, week (from Monday) or month containing
// now in VN time; "all" is everything from Epoch on.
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
	case "month":
		start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, VN)
		return start.UTC(), start.AddDate(0, 1, 0).UTC(), nil
	case "all":
		return Epoch, time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC), nil
	}
	return time.Time{}, time.Time{}, fmt.Errorf("%w: period must be day, week, month or all", ErrInvalid)
}

// Previous is the window before the one containing now (ok false for "all").
func Previous(period string, now time.Time) (time.Time, time.Time, bool) {
	if period == "all" {
		return time.Time{}, time.Time{}, false
	}
	from, _, err := Period(period, now)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	pf, pt, _ := Period(period, from.Add(-time.Nanosecond))
	return pf, pt, true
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
	// Board is the Redis read model (nil or failing: rankings come straight
	// from Postgres, without the caller's own rank).
	Boards ports.Board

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

// Leaderboard sizes and freshness (GL-ADR-047).
const (
	// BoardCap is how many places a board keeps; beyond it a caller's rank
	// reads "BoardCap+".
	BoardCap = 10_000
	// LiveBoardTTL bounds staleness of an open window when an invalidation
	// is lost (the relay invalidates on every gift).
	LiveBoardTTL = time.Minute
	// ClosedBoardTTL: a finished window never changes.
	ClosedBoardTTL = 7 * 24 * time.Hour
	// RebuildEvery: one rebuild per board per this, across replicas.
	RebuildEvery = 3 * time.Second
)

// Rewards are the Coins paid to places 1–3 when a window closes (both
// creators and supporters). Days carry no reward.
var Rewards = map[string][3]int64{
	"day":   {0, 0, 0},
	"week":  {300, 200, 100},
	"month": {1000, 600, 300},
}

// BoardSide maps the API side to the gift column it ranks.
func BoardSide(side string) (string, error) {
	switch side {
	case "creators":
		return "RECEIVED", nil
	case "supporters":
		return "SENT", nil
	}
	return "", fmt.Errorf("%w: side must be creators or supporters", ErrInvalid)
}

// BoardKey names one board; the {hash tag} keeps its keys in one Redis slot.
func BoardKey(col string, from time.Time) string {
	return fmt.Sprintf("cm:lb:{%s:%d}", col, from.Unix())
}

// BoardKeys are the boards a gift sent at t changes (every period, both sides).
func BoardKeys(t time.Time) []string {
	var out []string
	for _, p := range []string{"day", "week", "month", "all"} {
		from, _, _ := Period(p, t)
		out = append(out, BoardKey("RECEIVED", from), BoardKey("SENT", from))
	}
	return out
}

// Ranked is one place of a leaderboard; PrevRank is the place in the
// previous window (0: not ranked then).
type Ranked struct {
	ports.Supporter
	Rank     int
	PrevRank int64
}

// MyRank is the caller's place: Rank 0 with Coins 0 = no gift in the window;
// Beyond = past BoardCap. ToNext is the Coins needed to pass the place above.
type MyRank struct {
	Rank   int64
	Coins  int64
	Gifts  int64
	ToNext int64
	Beyond bool
}

// LeaderboardView is one period and side as the API shows it.
type LeaderboardView struct {
	From, To time.Time
	Items    []Ranked
	Me       *MyRank // nil when the read model is down
}

// ensure makes the board of [from, to) fresh, rebuilding it from Postgres
// under the cross-replica lock; false when Redis cannot serve it.
func (e *Engagement) ensure(ctx context.Context, col string, from, to time.Time, ttl time.Duration) bool {
	if e.Boards == nil {
		return false
	}
	k := BoardKey(col, from)
	fresh, err := e.Boards.Fresh(ctx, k)
	if err != nil {
		return false
	}
	if fresh {
		return true
	}
	got, err := e.Boards.Lock(ctx, k, RebuildEvery)
	if err != nil {
		return false
	}
	if !got {
		return true // another process is rebuilding: serve the current data
	}
	rows, err := e.Store.Leaderboard(ctx, col, from, to, BoardCap)
	if err != nil {
		return true
	}
	return e.Boards.Replace(ctx, k, rows, ttl) == nil
}

// Leaderboard ranks creators (Coins received) or supporters (Coins sent) in
// the current VN day, week or month, or all time, with the caller's own
// place and each row's place in the previous window. It reads the Redis
// read model and falls back to Postgres (no "me") when Redis is down.
func (e *Engagement) Leaderboard(ctx context.Context, p Principal, period, side string, limit int) (LeaderboardView, error) {
	me, err := e.actor(ctx, p)
	if err != nil {
		return LeaderboardView{}, err
	}
	col, err := BoardSide(side)
	if err != nil {
		return LeaderboardView{}, err
	}
	now := e.now()
	from, to, err := Period(period, now)
	if err != nil {
		return LeaderboardView{}, err
	}
	if limit < 1 || limit > MaxLeaderboard {
		limit = 20
	}
	v := LeaderboardView{From: from, To: to}
	k := BoardKey(col, from)
	if e.ensure(ctx, col, from, to, LiveBoardTTL) {
		top, ok, err := e.Boards.Top(ctx, k, limit)
		if err == nil && ok {
			v.Items = rank(top)
			v.Me = e.myRank(ctx, k, me, v.Items)
			if pf, pt, has := Previous(period, now); has && len(v.Items) > 0 && e.ensure(ctx, col, pf, pt, ClosedBoardTTL) {
				ids := make([]uuid.UUID, len(v.Items))
				for i, it := range v.Items {
					ids[i] = it.UserID
				}
				if prev, err := e.Boards.Ranks(ctx, BoardKey(col, pf), ids); err == nil {
					for i := range v.Items {
						v.Items[i].PrevRank = prev[v.Items[i].UserID]
					}
				}
			}
			return v, nil
		}
	}
	// Degraded: Postgres directly, cached in-process for LeaderboardTTL.
	items, err := e.fallback(ctx, col, from, to, limit, now)
	if err != nil {
		return v, fail(err)
	}
	v.Items = rank(items)
	return v, nil
}

func rank(rows []ports.Supporter) []Ranked {
	out := make([]Ranked, len(rows))
	for i, r := range rows {
		out[i] = Ranked{Supporter: r, Rank: i + 1}
	}
	return out
}

func (e *Engagement) myRank(ctx context.Context, k string, me uuid.UUID, top []Ranked) *MyRank {
	r, row, err := e.Boards.Rank(ctx, k, me)
	if err != nil {
		return nil
	}
	m := &MyRank{Rank: r, Coins: row.Coins, Gifts: row.Gifts}
	if r == 0 {
		return m
	}
	if r > 1 {
		if int(r-1) <= len(top) {
			m.ToNext = top[r-2].Coins - row.Coins + 1
		} else if above, ok, err := e.Boards.Top(ctx, k, int(r-1)); err == nil && ok && len(above) == int(r-1) {
			m.ToNext = above[r-2].Coins - row.Coins + 1
		}
	}
	m.Beyond = r >= BoardCap
	return m
}

func (e *Engagement) fallback(ctx context.Context, col string, from, to time.Time, limit int, now time.Time) ([]ports.Supporter, error) {
	key := fmt.Sprintf("%s|%s|%d", col, from.Format(time.RFC3339), limit)
	e.mu.Lock()
	if c, ok := e.cache[key]; ok && now.Sub(c.at) < LeaderboardTTL {
		e.mu.Unlock()
		return c.items, nil
	}
	e.mu.Unlock()
	items, err := e.Store.Leaderboard(ctx, col, from, to, limit)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	if e.cache == nil || len(e.cache) > 64 {
		e.cache = map[string]cachedBoard{}
	}
	e.cache[key] = cachedBoard{at: now, items: items}
	e.mu.Unlock()
	return items, nil
}

// MaxHallWindows bounds the Hall of Fame history per request.
const MaxHallWindows = 12

// Hall is the Hall of Fame: the top 3 of the latest closed days, weeks or
// months, with the Coins each was rewarded.
func (e *Engagement) Hall(ctx context.Context, p Principal, period, side string, windows int) ([]ports.Winner, error) {
	if _, err := e.actor(ctx, p); err != nil {
		return nil, err
	}
	col, err := BoardSide(side)
	if err != nil {
		return nil, err
	}
	if _, ok := Rewards[period]; !ok {
		return nil, fmt.Errorf("%w: period must be day, week or month", ErrInvalid)
	}
	if windows < 1 || windows > MaxHallWindows {
		windows = 4
	}
	out, err := e.Store.Hall(ctx, period, col, windows)
	return out, fail(err)
}

// MaxTitleUsers bounds one titles lookup.
const MaxTitleUsers = 50

// Titles returns the latest wins (≤ 3 each) of up to MaxTitleUsers people,
// shown as badges beside their names.
func (e *Engagement) Titles(ctx context.Context, p Principal, users []uuid.UUID) ([]ports.Winner, error) {
	if _, err := e.actor(ctx, p); err != nil {
		return nil, err
	}
	if len(users) > MaxTitleUsers {
		return nil, fmt.Errorf("%w: at most %d people", ErrInvalid, MaxTitleUsers)
	}
	out, err := e.Store.Titles(ctx, users)
	return out, fail(err)
}

// CloseBack is how many finished windows per period the closer looks back
// at, so a relay that was down for a while still closes them.
const CloseBack = 3

// CloseDue closes every finished day, week and month window (both sides)
// that is not closed yet: records its top 3 and pays their rewards. Safe to
// run from several replicas at once; returns how many windows it closed.
func (e *Engagement) CloseDue(ctx context.Context) (int, error) {
	now := e.now()
	n := 0
	for _, period := range []string{"day", "week", "month"} {
		at := now
		for back := 0; back < CloseBack; back++ {
			from, to, ok := Previous(period, at)
			if !ok {
				break
			}
			for _, col := range []string{"RECEIVED", "SENT"} {
				closed, err := e.Store.CloseWindow(ctx, ports.ClosedWindow{Period: period, Side: col, From: from, To: to}, Rewards[period], now)
				if err != nil {
					return n, err
				}
				if closed {
					n++
				}
			}
			at = from
		}
	}
	return n, nil
}
