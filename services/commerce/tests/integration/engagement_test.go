package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/postgres"
	app "github.com/devcldkai229/glitch/services/commerce/internal/application/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/catalog"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
	"github.com/devcldkai229/glitch/services/commerce/internal/relay"
)

// TestLiveEngagement (GL-ADR-046): only the host sets a goal on a live
// broadcast; progress counts committed gifts since the goal started (not
// before, not refunded); top supporters rank senders by coins; a viewer who
// may not watch sees nothing; leaderboards rank creators and supporters in
// the VN day and week; a goal change reaches the lane as one frame.
func TestLiveEngagement(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	store := &postgres.Store{Pool: pool}
	host, alice, bob := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	live, hidden := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	bc := &broadcasts{pol: map[uuid.UUID]ports.GiftPolicy{
		live:   {Live: true, GiftsEnabled: true, MayWatch: true, Generation: 1, HostID: host},
		hidden: {Live: true, GiftsEnabled: true, MayWatch: false, Generation: 1, HostID: host},
	}}
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	var fx effects
	for _, g := range cat.Gifts {
		fx = append(fx, ports.GiftEffect{ItemID: uuid.Must(uuid.NewV7()), Slug: g.Effect, Revision: 1})
	}
	// 2026-12-01 10:00 UTC = 17:00 in Vietnam (a Tuesday).
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	svc := &app.Service{Store: store, Users: users{"host": host, "alice": alice, "bob": bob}, Broadcasts: bc, Effects: fx,
		Now: func() time.Time { return now }}
	eng := &app.Engagement{Service: svc, Store: store}
	if _, err := svc.SyncCatalog(ctx, cat); err != nil {
		t.Fatal(err)
	}
	H, A, B := app.Principal{Issuer: "i", Subject: "host"}, app.Principal{Issuer: "i", Subject: "alice"}, app.Principal{Issuer: "i", Subject: "bob"}
	for _, p := range []app.Principal{A, B} {
		if _, err := svc.ClaimDaily(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	gifts, _ := svc.Catalog(ctx, A)
	gift := gifts[0]
	send := func(p app.Principal, qty int, key string) ports.Receipt {
		t.Helper()
		r, _, err := svc.Send(ctx, app.SendInput{Principal: p, Broadcast: live, Gift: gift.ID, Quantity: qty, Key: key})
		if err != nil {
			t.Fatalf("send %s: %v", key, err)
		}
		return r
	}
	send(A, 1, "before-goal-1") // before the goal: not progress

	// Goal rules.
	if _, err := eng.SetGoal(ctx, A, live, "Nope", 10, nil); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a viewer sets no goal: %v", err)
	}
	if _, err := eng.SetGoal(ctx, H, live, "  ", 10, nil); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("empty title: %v", err)
	}
	if _, err := eng.SetGoal(ctx, H, live, "Mục tiêu", 0, nil); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("zero target: %v", err)
	}
	now = now.Add(time.Minute)
	target := 3 * gift.Price
	g, err := eng.SetGoal(ctx, H, live, "Mục tiêu tối nay", target, nil)
	if err != nil {
		t.Fatal(err)
	}

	now = now.Add(time.Minute)
	ra := send(A, 2, "after-goal-a")
	send(B, 1, "after-goal-b")
	board, err := eng.Board(ctx, A, live, 10)
	if err != nil || board.Goal == nil || board.Goal.ID != g.ID {
		t.Fatalf("board: %+v %v", board, err)
	}
	if board.Goal.Progress != 3*gift.Price {
		t.Fatalf("progress counts gifts since the goal only: %d want %d", board.Goal.Progress, 3*gift.Price)
	}
	if len(board.Supporters) != 2 || board.Supporters[0].UserID != alice || board.Supporters[0].Coins != 3*gift.Price || board.Supporters[1].UserID != bob {
		t.Fatalf("supporters: %+v", board.Supporters)
	}

	// A refund leaves the goal and the ranks.
	if _, err := svc.Refund(ctx, ra.ID, host); err != nil {
		t.Fatal(err)
	}
	board, _ = eng.Board(ctx, B, live, 10)
	if board.Goal.Progress != gift.Price || board.Supporters[0].Coins != gift.Price {
		t.Fatalf("refunded gifts never count: %d %+v", board.Goal.Progress, board.Supporters)
	}
	if _, err := eng.Board(ctx, A, hidden, 10); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a viewer who may not watch sees no board: %v", err)
	}

	// A new goal replaces the active one; ending clears it.
	if _, err := eng.SetGoal(ctx, H, live, "Mục tiêu 2", 100, nil); err != nil {
		t.Fatal(err)
	}
	var active int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM commerce.live_goals WHERE broadcast_id = $1 AND state = 'ACTIVE'`, live).Scan(&active)
	if active != 1 {
		t.Fatalf("one active goal per live: %d", active)
	}
	if err := eng.EndGoal(ctx, A, live); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a viewer ends no goal: %v", err)
	}
	if err := eng.EndGoal(ctx, H, live); err != nil {
		t.Fatal(err)
	}
	if b, _ := eng.Board(ctx, A, live, 10); b.Goal != nil {
		t.Fatal("no goal after ending it")
	}

	// A goal made of gifts: which gifts, how many of each (no Coin target).
	other := gifts[1]
	if _, err := eng.SetGoal(ctx, H, live, "Quà", 0, nil); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a goal needs Coins or gifts: %v", err)
	}
	if _, err := eng.SetGoal(ctx, H, live, "Quà", 0, []app.GoalItemInput{{Gift: gift.ID, Quantity: 1}, {Gift: gift.ID, Quantity: 2}}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("each gift once: %v", err)
	}
	if _, err := eng.SetGoal(ctx, H, live, "Quà", 0, []app.GoalItemInput{{Gift: uuid.Must(uuid.NewV7()), Quantity: 1}}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("an unknown gift: %v", err)
	}
	now = now.Add(time.Minute)
	gg, err := eng.SetGoal(ctx, H, live, "3 tim + 1 quà khác", 0, []app.GoalItemInput{{Gift: gift.ID, Quantity: 3}, {Gift: other.ID, Quantity: 1}})
	if err != nil || len(gg.Items) != 2 || gg.Items[0].SKU != gift.SKU {
		t.Fatalf("gift goal: %+v %v", gg, err)
	}
	now = now.Add(time.Minute)
	send(A, 2, "gift-goal-a")
	b2, _ := eng.Board(ctx, B, live, 10)
	if b2.Goal == nil || b2.Goal.Target != 0 || b2.Goal.Items[0].Progress != 2 || b2.Goal.Items[1].Progress != 0 || b2.Goal.Reached() {
		t.Fatalf("gift progress counts quantities of each gift: %+v", b2.Goal)
	}
	send(B, 1, "gift-goal-b")
	if _, _, err := svc.Send(ctx, app.SendInput{Principal: A, Broadcast: live, Gift: other.ID, Quantity: 1, Key: "gift-goal-c"}); err != nil {
		t.Fatal(err)
	}
	b3, _ := eng.Board(ctx, B, live, 10)
	if b3.Goal.Items[0].Progress != 3 || b3.Goal.Items[1].Progress != 1 || !b3.Goal.Reached() {
		t.Fatalf("every gift met → reached: %+v", b3.Goal)
	}
	if err := eng.EndGoal(ctx, H, live); err != nil {
		t.Fatal(err)
	}

	// Leaderboards (VN day / week).
	// No read model here: rankings come straight from Postgres, no "me".
	cv, err := eng.Leaderboard(ctx, A, "day", "creators", 10)
	creators, from, to := cv.Items, cv.From, cv.To
	if err != nil || len(creators) != 1 || creators[0].UserID != host || creators[0].Coins != 5*gift.Price+other.Price || cv.Me != nil {
		t.Fatalf("creators today: %+v %v", cv, err)
	}
	if from != time.Date(2026, 11, 30, 17, 0, 0, 0, time.UTC) || to != from.Add(24*time.Hour) {
		t.Fatalf("VN day window: %v %v", from, to)
	}
	sv, err := eng.Leaderboard(ctx, A, "week", "supporters", 10)
	sup := sv.Items
	if err != nil || len(sup) != 2 || sup[0].UserID != alice || sup[0].Coins != 3*gift.Price+other.Price || sup[1].UserID != bob || sup[1].Rank != 2 {
		t.Fatalf("supporters this week: %+v %v", sup, err)
	}
	wf, _, _ := app.Period("week", now)
	if wf != time.Date(2026, 11, 29, 17, 0, 0, 0, time.UTC) { // Monday 00:00 ICT
		t.Fatalf("VN week starts Monday: %v", wf)
	}
	if _, err := eng.Leaderboard(ctx, A, "year", "creators", 10); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("unknown period: %v", err)
	}

	// Each goal change reaches the lane once, without numbers.
	pub := &frames{}
	rl := &relay.Relay{Pool: pool, Publisher: pub, Limit: 500}
	for {
		n, err := rl.ProcessOnce(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			break
		}
	}
	goalFrames := 0
	for _, f := range pub.got {
		if f == relay.Channel(live)+` {"type":"goal"}` {
			goalFrames++
		}
	}
	if goalFrames != 5 { // set, replace, end, gift goal, end
		t.Fatalf("goal frames: %d (%v)", goalFrames, pub.got)
	}
}
