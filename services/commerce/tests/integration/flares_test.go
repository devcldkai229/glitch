package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/postgres"
	app "github.com/devcldkai229/glitch/services/commerce/internal/application/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/catalog"
	"github.com/devcldkai229/glitch/services/commerce/internal/domain/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
	"github.com/devcldkai229/glitch/services/commerce/internal/relay"
)

type users map[string]uuid.UUID

func (u users) Resolve(_ context.Context, _, subject string) (uuid.UUID, error) {
	id, ok := u[subject]
	if !ok {
		return uuid.Nil, ports.ErrInactive
	}
	return id, nil
}

type broadcasts struct {
	mu  sync.Mutex
	pol map[uuid.UUID]ports.GiftPolicy
	n   int
}

func (b *broadcasts) GiftPolicy(_ context.Context, id, _ uuid.UUID) (ports.GiftPolicy, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.n++
	p, ok := b.pol[id]
	if !ok {
		return ports.GiftPolicy{}, ports.ErrNotFound
	}
	return p, nil
}

type effects []ports.GiftEffect

func (e effects) GiftEffects(context.Context) ([]ports.GiftEffect, error) { return e, nil }

type frames struct {
	mu  sync.Mutex
	got []string
}

func (f *frames) Publish(_ context.Context, ch string, frame []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, ch+" "+string(frame))
	return nil
}

// TestFlaresLedger: daily grant once per day under concurrency; concurrent
// sends past the balance succeed exactly floor(balance/price) times and never
// go negative; a retry returns the first receipt without a second charge; the
// same key with another request conflicts; policy gates (not live, gifts
// off, self, cannot watch); refund once; reconciliation finds no drift; the
// relay turns gift.sent into one lane frame per send.
func TestFlaresLedger(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	store := &postgres.Store{Pool: pool}
	host, alice, bob := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	live, ended, quiet := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	bc := &broadcasts{pol: map[uuid.UUID]ports.GiftPolicy{
		live:  {Live: true, GiftsEnabled: true, MayWatch: true, Generation: 2, HostID: host},
		ended: {Live: false, GiftsEnabled: true, MayWatch: true, Generation: 1, HostID: host},
		quiet: {Live: true, GiftsEnabled: false, MayWatch: true, Generation: 1, HostID: host},
	}}
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	var fx effects
	for i, g := range cat.Gifts {
		if i == len(cat.Gifts)-1 {
			break // one effect missing in Cosmetics: that gift is skipped, not invented
		}
		fx = append(fx, ports.GiftEffect{ItemID: uuid.Must(uuid.NewV7()), Slug: g.Effect, Revision: 1})
	}
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	svc := &app.Service{Store: store, Users: users{"host": host, "alice": alice, "bob": bob}, Broadcasts: bc, Effects: fx,
		Now: func() time.Time { return now }}
	if n, err := svc.SyncCatalog(ctx, cat); err != nil || n != len(cat.Gifts)-1 {
		t.Fatalf("sync: %d %v", n, err)
	}
	if n, _ := svc.SyncCatalog(ctx, cat); n != 0 {
		t.Fatalf("a second sync changes nothing: %d", n)
	}
	// A new effect revision re-pins the gift.
	fx[0].Revision = 2
	svc.Effects = fx
	if n, _ := svc.SyncCatalog(ctx, cat); n != 1 {
		t.Fatalf("re-pin: %d", n)
	}
	gifts, err := svc.Catalog(ctx, app.Principal{Issuer: "i", Subject: "alice"})
	if err != nil || len(gifts) != len(cat.Gifts)-1 || gifts[0].EffectRevision != 2 {
		t.Fatalf("catalog: %d %v", len(gifts), err)
	}
	star := gifts[1] // price 10
	if star.Price != 10 {
		t.Fatalf("catalog order: %+v", star)
	}
	A := app.Principal{Issuer: "i", Subject: "alice"}

	// A designer-listed effect (Cosmetics listing: price + tier) becomes a gift;
	// once unpublished it is retired and can no longer be sent.
	price, tier := int64(42), "MEDIUM"
	svc.Effects = append(fx, ports.GiftEffect{ItemID: uuid.Must(uuid.NewV7()), Slug: "dz-a1b2c3d4e5", Revision: 1,
		NameEN: "Aurora", NameVI: "Cực quang", Origin: "DESIGNER", Price: &price, Tier: &tier})
	if n, err := svc.SyncCatalog(ctx, cat); err != nil || n != 1 {
		t.Fatalf("designer gift sync: %d %v", n, err)
	}
	withDesigner, _ := svc.Catalog(ctx, A)
	dz := withDesigner[len(withDesigner)-1]
	if len(withDesigner) != len(gifts)+1 || dz.SKU != "dz-a1b2c3d4e5" || dz.Price != 42 || dz.Tier != "MEDIUM" || dz.NameVI != "Cực quang" {
		t.Fatalf("designer gift listed: %+v", dz)
	}
	svc.Effects = fx
	if n, _ := svc.SyncCatalog(ctx, cat); n != 1 {
		t.Fatalf("unlisted designer gift retired: %d", n)
	}
	if after, _ := svc.Catalog(ctx, A); len(after) != len(gifts) {
		t.Fatalf("retired gift still offered: %d", len(after))
	}
	if _, err := store.Gift(ctx, dz.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("a retired gift cannot be sent: %v", err)
	}

	// Daily grant: 20 concurrent claims → exactly one grant of 100.
	var wg sync.WaitGroup
	var mu sync.Mutex
	granted := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			g, err := svc.ClaimDaily(ctx, A)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				t.Errorf("claim: %v", err)
			} else if !g.Already && g.Granted > 0 {
				granted++
			}
		}()
	}
	wg.Wait()
	w, _ := svc.Wallet(ctx, A)
	if granted != 1 || w.Balance != flares.DailyGrant || !w.ClaimedToday {
		t.Fatalf("one grant per day: %d grants, balance %d", granted, w.Balance)
	}

	// 25 concurrent sends of 10 credits against 100 → exactly 10 succeed.
	ok, poor := 0, 0
	for i := 0; i < 25; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _, err := svc.Send(ctx, app.SendInput{Principal: A, Broadcast: live, Gift: star.ID, Quantity: 1, Key: fmt.Sprintf("send-key-%03d", i)})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, app.ErrInsufficient):
				poor++
			default:
				t.Errorf("send %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	w, _ = svc.Wallet(ctx, A)
	if ok != 10 || poor != 15 || w.Balance != 0 {
		t.Fatalf("overspend: ok=%d poor=%d balance=%d", ok, poor, w.Balance)
	}

	// Retry with the same key: first receipt, no charge, no policy call.
	now = now.Add(24 * time.Hour)
	if _, err := svc.ClaimDaily(ctx, A); err != nil {
		t.Fatal(err)
	}
	r1, replay, err := svc.Send(ctx, app.SendInput{Principal: A, Broadcast: live, Gift: star.ID, Quantity: 2, Key: "retry-key-0001"})
	if err != nil || replay || r1.Total != 20 || r1.BalanceAfter != 80 || r1.RecipientID != host || r1.Generation != 2 ||
		r1.EffectItemID != star.EffectItemID {
		t.Fatalf("send: %+v %v %v", r1, replay, err)
	}
	calls := bc.n
	r2, replay, err := svc.Send(ctx, app.SendInput{Principal: A, Broadcast: live, Gift: star.ID, Quantity: 2, Key: "retry-key-0001"})
	if err != nil || !replay || r2.ID != r1.ID || r2.BalanceAfter != 80 || bc.n != calls {
		t.Fatalf("retry: %+v %v %v", r2, replay, err)
	}
	if _, _, err := svc.Send(ctx, app.SendInput{Principal: A, Broadcast: live, Gift: star.ID, Quantity: 3, Key: "retry-key-0001"}); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("same key, other request: %v", err)
	}
	// Concurrent retries of one new key charge once.
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := svc.Send(ctx, app.SendInput{Principal: A, Broadcast: live, Gift: star.ID, Quantity: 1, Key: "burst-key-0001"}); err != nil {
				t.Errorf("burst: %v", err)
			}
		}()
	}
	wg.Wait()
	if w, _ = svc.Wallet(ctx, A); w.Balance != 70 {
		t.Fatalf("one charge for ten concurrent retries: %d", w.Balance)
	}

	// Policy gates.
	for name, c := range map[string]struct {
		p    app.Principal
		bid  uuid.UUID
		want error
	}{
		"not live":     {A, ended, app.ErrNotLive},
		"gifts off":    {A, quiet, app.ErrGiftsOff},
		"unknown":      {A, uuid.Must(uuid.NewV7()), app.ErrNotFound},
		"self gift":    {app.Principal{Issuer: "i", Subject: "host"}, live, app.ErrInvalid},
		"inactive":     {app.Principal{Issuer: "i", Subject: "ghost"}, live, app.ErrInactive},
		"bad quantity": {A, live, app.ErrInvalid},
	} {
		q := 1
		if name == "bad quantity" {
			q = 100
		}
		if _, _, err := svc.Send(ctx, app.SendInput{Principal: c.p, Broadcast: c.bid, Gift: star.ID, Quantity: q, Key: "gate-" + uuid.NewString()}); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, _, err := svc.Send(ctx, app.SendInput{Principal: A, Broadcast: live, Gift: star.ID, Quantity: 1, Key: "short"}); !errors.Is(err, app.ErrInvalid) {
		t.Errorf("short key: %v", err)
	}

	// Receipts: keyset, newest first, only mine.
	rs, err := svc.Receipts(ctx, A, nil, nil, 5)
	if err != nil || len(rs) != 5 || rs[0].SenderID != alice {
		t.Fatalf("receipts: %d %v", len(rs), err)
	}
	more, _ := svc.Receipts(ctx, A, &rs[4].CreatedAt, &rs[4].ID, 50)
	if len(rs)+len(more) != 12 {
		t.Fatalf("all receipts across pages: %d", len(rs)+len(more))
	}
	if b, _ := svc.Receipts(ctx, app.Principal{Issuer: "i", Subject: "bob"}, nil, nil, 50); len(b) != 0 {
		t.Fatal("someone else's receipts")
	}

	// Refund once, concurrently.
	op := uuid.Must(uuid.NewV7())
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r, err := svc.Refund(ctx, r1.ID, op); err != nil || r.State != "REFUNDED" {
				t.Errorf("refund: %v %v", r.State, err)
			}
		}()
	}
	wg.Wait()
	if w, _ = svc.Wallet(ctx, A); w.Balance != 90 {
		t.Fatalf("refund credits once: %d", w.Balance)
	}
	if _, err := svc.Refund(ctx, uuid.Must(uuid.NewV7()), op); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("refund unknown: %v", err)
	}

	rep, err := svc.Reconcile(ctx)
	if err != nil || len(rep.Mismatches) != 0 || rep.Imbalance != 0 || rep.Accounts != 1 {
		t.Fatalf("reconcile: %+v %v", rep, err)
	}

	// Relay: one frame per send on the broadcast channel, no balances.
	pub := &frames{}
	rl := &relay.Relay{Pool: pool, Publisher: pub}
	rl.Drain(ctx)
	rl.Drain(ctx)
	if len(pub.got) != 12 {
		t.Fatalf("gift frames: %d", len(pub.got))
	}
	var f map[string]any
	ch := "rt:live:" + live.String() + " "
	if pub.got[0][:len(ch)] != ch || json.Unmarshal([]byte(pub.got[0][len(ch):]), &f) != nil || f["type"] != "gift" {
		t.Fatalf("frame: %s", pub.got[0])
	}
	if _, leak := f["balance"]; leak {
		t.Fatal("a frame never carries a balance")
	}
	var pending int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM commerce.outbox_events WHERE published_at IS NULL`).Scan(&pending)
	if pending != 0 {
		t.Fatalf("undelivered rows: %d", pending)
	}
}
