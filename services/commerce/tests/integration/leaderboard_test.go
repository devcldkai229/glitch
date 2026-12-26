package integration_test

import (
	"context"
	"errors"
	"github.com/devcldkai229/glitch/libs/go/platform/testenv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/redisboard"
	app "github.com/devcldkai229/glitch/services/commerce/internal/application/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/catalog"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

func redisClient(t *testing.T) *redis.Client {
	t.Helper()
	ctx := context.Background()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image: "redis:7-alpine", ExposedPorts: []string{"6379/tcp"},
			WaitingFor: wait.ForLog("Ready to accept connections").WithStartupTimeout(60 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		testenv.Unavailable(t, "redis container", err)
	}
	t.Cleanup(func() { _ = c.Terminate(context.Background()) })
	host, _ := c.Host(ctx)
	port, _ := c.MappedPort(ctx, "6379")
	r := redis.NewClient(&redis.Options{Addr: host + ":" + port.Port()})
	t.Cleanup(func() { _ = r.Close() })
	return r
}

// TestLeaderboardsReadModelAndClose (GL-ADR-047): the Redis board ranks like
// Postgres and adds the caller's place, the Coins to pass the place above and
// each row's place last week; a new gift shows once its boards are
// invalidated; with Redis gone the ranking still comes (without "me"). The
// closer records a finished week's top 3 once, pays their rewards with a
// balanced ledger, and the Hall of Fame and titles show them.
func TestLeaderboardsReadModelAndClose(t *testing.T) {
	pool := migrated(t)
	rdb := redisClient(t)
	ctx := context.Background()
	store := &postgres.Store{Pool: pool}
	host1, host2 := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	ann, ben, cat, dan := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	live1, live2 := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	bc := &broadcasts{pol: map[uuid.UUID]ports.GiftPolicy{
		live1: {Live: true, GiftsEnabled: true, MayWatch: true, Generation: 1, HostID: host1},
		live2: {Live: true, GiftsEnabled: true, MayWatch: true, Generation: 1, HostID: host2},
	}}
	ct, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	var fx effects
	for _, g := range ct.Gifts {
		fx = append(fx, ports.GiftEffect{ItemID: uuid.Must(uuid.NewV7()), Slug: g.Effect, Revision: 1})
	}
	// Last week: Tuesday 2026-11-24 10:00 UTC; this week: Tuesday 2026-12-01.
	now := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	svc := &app.Service{Store: store, Users: users{"ann": ann, "ben": ben, "cat": cat, "dan": dan, "h1": host1, "h2": host2},
		Broadcasts: bc, Effects: fx, Now: func() time.Time { return now }}
	if _, err := svc.SyncCatalog(ctx, ct); err != nil {
		t.Fatal(err)
	}
	board := redisboard.Board{R: rdb}
	eng := &app.Engagement{Service: svc, Store: store, Boards: board}
	P := func(s string) app.Principal { return app.Principal{Issuer: "i", Subject: s} }
	gifts, _ := svc.Catalog(ctx, P("ann"))
	gift := gifts[0]
	price := gift.Price
	n := 0
	send := func(who string, live uuid.UUID, qty int) {
		t.Helper()
		n++
		if _, err := svc.ClaimDaily(ctx, P(who)); err != nil {
			t.Fatal(err)
		}
		if _, _, err := svc.Send(ctx, app.SendInput{Principal: P(who), Broadcast: live, Gift: gift.ID, Quantity: qty, Key: "lb-send-" + string(rune('a'+n)) + who}); err != nil {
			t.Fatal(err)
		}
	}
	// Last week: ben > ann.
	send("ben", live1, 3)
	send("ann", live1, 1)

	// This week: ann 4, cat 2, ben 1; dan nothing. host1 gets 5, host2 2.
	now = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	svc.Now = func() time.Time { return now }
	send("ann", live1, 4)
	send("cat", live2, 2)
	send("ben", live1, 1)

	v, err := eng.Leaderboard(ctx, P("ben"), "week", "supporters", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Items) != 2 || v.Items[0].UserID != ann || v.Items[1].UserID != cat || v.Items[0].Coins != 4*price {
		t.Fatalf("top 2: %+v", v.Items)
	}
	if v.Items[0].PrevRank != 2 || v.Items[1].PrevRank != 0 {
		t.Fatalf("last week's places: ann was 2nd, cat absent: %+v", v.Items)
	}
	if v.Me == nil || v.Me.Rank != 3 || v.Me.Coins != price || v.Me.ToNext != price+1 {
		t.Fatalf("ben's place outside the shown top 2 and the Coins to pass cat: %+v", v.Me)
	}
	if v, _ := eng.Leaderboard(ctx, P("dan"), "week", "supporters", 10); v.Me == nil || v.Me.Rank != 0 {
		t.Fatalf("no gift this week = no place: %+v", v.Me)
	}
	all, _ := eng.Leaderboard(ctx, P("dan"), "all", "creators", 10)
	if len(all.Items) != 2 || all.Items[0].UserID != host1 || all.Items[0].Coins != 9*price {
		t.Fatalf("all time creators: %+v", all.Items)
	}
	month, _ := eng.Leaderboard(ctx, P("dan"), "month", "supporters", 10)
	if len(month.Items) != 3 || month.Items[0].UserID != ann {
		t.Fatalf("December so far: %+v", month.Items)
	}

	// A new gift shows once the boards it touches are invalidated (the relay does this).
	send("dan", live2, 9)
	if v, _ := eng.Leaderboard(ctx, P("dan"), "week", "supporters", 10); v.Items[0].UserID == dan {
		t.Fatal("fresh board must be served until invalidated")
	}
	if err := board.Invalidate(ctx, app.BoardKeys(now)...); err != nil {
		t.Fatal(err)
	}
	// A board is rebuilt at most once per RebuildEvery (bounds Postgres load).
	time.Sleep(app.RebuildEvery + 200*time.Millisecond)
	if v, _ := eng.Leaderboard(ctx, P("dan"), "week", "supporters", 10); v.Items[0].UserID != dan || v.Me.Rank != 1 || v.Me.ToNext != 0 {
		t.Fatalf("after invalidation dan leads: %+v me=%+v", v.Items, v.Me)
	}

	// Redis gone: still ranked (Postgres), no "me".
	down := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond})
	defer down.Close()
	degraded := &app.Engagement{Service: svc, Store: store, Boards: redisboard.Board{R: down}}
	if v, err := degraded.Leaderboard(ctx, P("dan"), "week", "supporters", 10); err != nil || len(v.Items) != 4 || v.Me != nil {
		t.Fatalf("degraded: %+v %v", v, err)
	}

	// Closing: last week's supporters (ben 3, ann 1) and creators (host1).
	closed, err := eng.CloseDue(ctx)
	if err != nil || closed == 0 {
		t.Fatalf("close due: %d %v", closed, err)
	}
	again, err := eng.CloseDue(ctx)
	if err != nil || again != 0 {
		t.Fatalf("closing twice closes nothing: %d %v", again, err)
	}
	hall, err := eng.Hall(ctx, P("dan"), "week", "supporters", 4)
	if err != nil || len(hall) != 2 || hall[0].UserID != ben || hall[0].Rank != 1 || hall[1].UserID != ann {
		t.Fatalf("hall of fame (last week supporters): %+v %v", hall, err)
	}
	if hall[0].RewardCoins != app.Rewards["week"][0] || hall[1].RewardCoins != app.Rewards["week"][1] {
		t.Fatalf("weekly rewards: %+v", hall)
	}
	w, err := svc.Wallet(ctx, P("ben"))
	if err != nil {
		t.Fatal(err)
	}
	var paid int64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(reward_coins), 0) FROM commerce.leaderboard_winners WHERE user_id = $1`, ben).Scan(&paid); err != nil {
		t.Fatal(err)
	}
	if paid < app.Rewards["week"][0] || w.Balance < paid {
		t.Fatalf("ben was paid his rewards: paid=%d balance=%d", paid, w.Balance)
	}
	rep, err := store.Reconcile(ctx)
	if err != nil || len(rep.Mismatches) != 0 || rep.Imbalance != 0 {
		t.Fatalf("ledger stays balanced after rewards: %+v %v", rep, err)
	}
	titles, err := eng.Titles(ctx, P("dan"), []uuid.UUID{ben, dan})
	if err != nil || len(titles) == 0 || titles[0].UserID != ben {
		t.Fatalf("titles: %+v %v", titles, err)
	}
	if _, err := eng.Hall(ctx, P("dan"), "all", "creators", 4); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("all time has no hall: %v", err)
	}
}
