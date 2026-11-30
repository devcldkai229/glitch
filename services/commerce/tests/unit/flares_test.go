package unit_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	httpapi "github.com/devcldkai229/glitch/services/commerce/internal/adapters/inbound/http"
	app "github.com/devcldkai229/glitch/services/commerce/internal/application/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/auth"
	"github.com/devcldkai229/glitch/services/commerce/internal/catalog"
	"github.com/devcldkai229/glitch/services/commerce/internal/domain/coins"
	"github.com/devcldkai229/glitch/services/commerce/internal/domain/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
	"github.com/devcldkai229/glitch/services/commerce/internal/relay"
)

func TestGrantAmountAndKeys(t *testing.T) {
	t.Parallel()
	for bal, want := range map[int64]int64{0: 100, 950: 50, 1000: 0, 5000: 0} {
		if got := flares.GrantAmount(bal); got != want {
			t.Errorf("grant at %d: %d, want %d", bal, got, want)
		}
	}
	now := time.Date(2026, 11, 30, 23, 59, 0, 0, time.FixedZone("ICT", 7*3600))
	if flares.DailyKey(now) != "daily:2026-11-30" || !flares.NextGrant(now).Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("daily key is the UTC day: %s %s", flares.DailyKey(now), flares.NextGrant(now))
	}
	for k, ok := range map[string]bool{"abcd1234": true, "short": false, "daily:2026-11-30": false, "refund:x-12345": false,
		"has space 1": false, strings.Repeat("a", 129): false, "ümlaut-key1": false} {
		if (flares.CheckKey(k) == nil) != ok {
			t.Errorf("key %q valid=%v", k, !ok)
		}
	}
	b, g := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if string(flares.SendHash(b, g, 1, false)) == string(flares.SendHash(b, g, 2, false)) {
		t.Error("quantity is part of the request hash")
	}
	if flares.CheckQuantity(0) == nil || flares.CheckQuantity(100) == nil || flares.CheckQuantity(99) != nil {
		t.Error("quantity bounds")
	}
	if _, err := catalog.Load(); err != nil {
		t.Fatalf("embedded catalog: %v", err)
	}
	if _, err := catalog.Parse([]byte(`{"schema":1,"gifts":[{"sku":"x1","name":{"en":"a","vi":"b"},"price":0,"tier":"SMALL","effect":"e"}]}`)); err == nil {
		t.Error("a zero price is refused")
	}
}

func TestGiftFrame(t *testing.T) {
	t.Parallel()
	b, s := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	ch, frame, err := relay.GiftFrame([]byte(`{"gift_send_id":"` + s.String() + `","broadcast_id":"` + b.String() +
		`","sku":"bloom","quantity":2,"total_units":50}`))
	if err != nil || ch != "rt:live:"+b.String() || !strings.Contains(string(frame), `"type":"gift"`) {
		t.Fatalf("%s %s %v", ch, frame, err)
	}
	if strings.Contains(string(frame), "total") || strings.Contains(string(frame), "balance") {
		t.Fatal("frames carry no amounts")
	}
	if _, _, err := relay.GiftFrame([]byte(`{"sku":"x"}`)); err == nil {
		t.Fatal("frames need ids")
	}
}

// TestLegendaryFrame: only a LEGENDARY gift is announced on every live; the
// frame names the receiving broadcast and the gift in both languages, ids for
// people, never amounts.
func TestLegendaryFrame(t *testing.T) {
	t.Parallel()
	b, s, from, to := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	fx := uuid.Must(uuid.NewV7())
	payload := func(rarity string) []byte {
		return []byte(`{"gift_send_id":"` + s.String() + `","broadcast_id":"` + b.String() + `","sender_id":"` + from.String() +
			`","recipient_id":"` + to.String() + `","sku":"phoenix","rarity":"` + rarity + `","name_en":"Phoenix Rise","name_vi":"Phượng hoàng",` +
			`"quantity":1,"total_units":500,"effect_item_id":"` + fx.String() + `","effect_revision":3}`)
	}
	frame, ok, err := relay.LegendaryFrame(payload("LEGENDARY"))
	if err != nil || !ok || !strings.Contains(string(frame), `"type":"legendary"`) || !strings.Contains(string(frame), b.String()) ||
		!strings.Contains(string(frame), "Phượng hoàng") || strings.Contains(string(frame), "total") ||
		!strings.Contains(string(frame), `"effect":{"item_id":"`+fx.String()+`","revision":3}`) {
		t.Fatalf("%s %v %v", frame, ok, err)
	}
	for _, r := range []string{"EPIC", "RARE", "COMMON", ""} {
		if _, ok, _ := relay.LegendaryFrame(payload(r)); ok {
			t.Fatalf("%q is not announced", r)
		}
	}
	if relay.GlobalChannel != "rt:live:global" {
		t.Fatal("global channel")
	}
}

type fakeVerifier struct{}

func (fakeVerifier) Verify(_ context.Context, bearer string) (auth.Claims, error) {
	switch bearer {
	case "Bearer alice":
		return auth.Claims{Subject: "alice", Issuer: "https://issuer", TokenUse: "access"}, nil
	case "Bearer ghost":
		return auth.Claims{Subject: "ghost", Issuer: "https://issuer", TokenUse: "access"}, nil
	}
	return auth.Claims{}, auth.ErrMissingToken
}

type fakeUsers struct{}

func (fakeUsers) Resolve(_ context.Context, _, subject string) (uuid.UUID, error) {
	if subject == "alice" {
		return uuid.MustParse("01a2f000-0000-7000-8000-0000000000aa"), nil
	}
	return uuid.Nil, ports.ErrInactive
}

type emptyStore struct{ ports.Store }

func (emptyStore) Wallet(context.Context, uuid.UUID, string) (ports.Wallet, error) {
	return ports.Wallet{Balance: 40}, nil
}

func (emptyStore) Vouchers(context.Context, uuid.UUID) ([]ports.Voucher, error) { return nil, nil }

func (emptyStore) ReceiptByKey(context.Context, uuid.UUID, string) (ports.Receipt, []byte, error) {
	return ports.Receipt{}, nil, ports.ErrNotFound
}

func (emptyStore) Gift(context.Context, uuid.UUID) (ports.Gift, error) {
	return ports.Gift{}, ports.ErrNotFound
}

// TestFlaresHTTP: token required, inactive accounts refused, Idempotency-Key
// required on sends, unknown gift → 404, wallet says simulated.
func TestFlaresHTTP(t *testing.T) {
	t.Parallel()
	svc := &app.Service{Store: emptyStore{}, Users: fakeUsers{}}
	mux := httpapi.NewMux(httpapi.Deps{Verifier: fakeVerifier{}, InternalKey: "k", Register: httpapi.RegisterFlares(svc)})
	bid := uuid.Must(uuid.NewV7()).String()
	cases := []struct {
		name, method, path, token, key, body string
		want                                 int
		contains                             string
	}{
		{"no token", "GET", "/v1/wallet", "", "", "", http.StatusUnauthorized, ""},
		{"inactive", "GET", "/v1/wallet", "ghost", "", "", http.StatusForbidden, "inactive"},
		{"wallet", "GET", "/v1/wallet", "alice", "", "", http.StatusOK, `"simulated":true`},
		{"send without key", "POST", "/v1/broadcasts/" + bid + "/gifts", "alice", "", `{"gift_id":"` + bid + `","quantity":1}`, http.StatusPreconditionRequired, ""},
		{"send bad id", "POST", "/v1/broadcasts/nope/gifts", "alice", "key-12345", `{}`, http.StatusBadRequest, ""},
		{"send bad body", "POST", "/v1/broadcasts/" + bid + "/gifts", "alice", "key-12345", `{`, http.StatusBadRequest, ""},
		{"send unknown gift", "POST", "/v1/broadcasts/" + bid + "/gifts", "alice", "key-12345", `{"gift_id":"` + bid + `","quantity":1}`, http.StatusNotFound, ""},
		{"refund needs key", "POST", "/internal/v1/gift-sends/" + bid + "/refund", "", "", `{}`, http.StatusUnauthorized, ""},
		{"receipts bad cursor", "GET", "/v1/me/gift-receipts?cursor=zzz", "alice", "", "", http.StatusBadRequest, ""},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		if c.key != "" {
			req.Header.Set("Idempotency-Key", c.key)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != c.want || !strings.Contains(rec.Body.String(), c.contains) {
			t.Errorf("%s: %d %s, want %d", c.name, rec.Code, rec.Body.String(), c.want)
		}
	}
}

func TestCoinRules(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	ok := coins.CardInput{Number: "5555 5555 5555 4444", CVC: "1234", Name: "Trần Thị B", Expiry: "12/26"}
	c, err := coins.CheckCard(ok, now)
	if err != nil || c.Brand != "MASTERCARD" || c.Last4 != "4444" {
		t.Fatalf("valid card: %+v %v", c, err)
	}
	// 12/26 means December 2026: valid through the end of that month.
	if _, err := coins.CheckCard(ok, time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("last day of the expiry month: %v", err)
	}
	if _, err := coins.CheckCard(ok, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)); !errors.Is(err, coins.ErrExpired) {
		t.Fatalf("after the expiry month: %v", err)
	}
	for _, exp := range []string{"13/26", "00/26", "1/26", "12-26", "ab/cd", ""} {
		bad := ok
		bad.Expiry = exp
		if _, err := coins.CheckCard(bad, now); !errors.Is(err, coins.ErrCard) {
			t.Fatalf("expiry %q: %v", exp, err)
		}
	}
	if coins.Bonus(1400, 20) != 280 || coins.Bonus(30, 20) != 6 || coins.Bonus(70, 0) != 0 {
		t.Fatal("bonus is 20% of the package, rounded down")
	}
	if p, ok := coins.PackageByCode("coin-3500"); !ok || p.AmountVND != 1_330_000 {
		t.Fatalf("package price: %+v", p)
	}
	if string(coins.RequestHash("coin-70", "CARD")) == string(coins.RequestHash("coin-70", "PAYOS")) {
		t.Fatal("method is part of the request")
	}
}
