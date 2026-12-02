// Package flares holds the Flares use cases (GL-ADR-042): wallet, daily
// grant, catalog, idempotent gift send, receipts, refund, reconciliation and
// the catalog sync that pins Cosmetics gift effects. Simulated credits only.
package flares

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/saga"

	"github.com/devcldkai229/glitch/services/commerce/internal/catalog"
	"github.com/devcldkai229/glitch/services/commerce/internal/domain/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Errors of the use cases (mapped to HTTP by the adapter).
var (
	ErrInvalid      = errors.New("flares: invalid request")
	ErrNotFound     = errors.New("flares: not found")
	ErrInactive     = errors.New("flares: account not active")
	ErrConflict     = errors.New("flares: idempotency key reused for a different request")
	ErrInsufficient = errors.New("flares: not enough credits")
	ErrNotLive      = errors.New("flares: the broadcast is not live")
	ErrGiftsOff     = errors.New("flares: the host turned gifts off")
	ErrUnavailable  = errors.New("flares: a dependency is unavailable")
)

// Principal is the verified caller.
type Principal struct{ Issuer, Subject string }

// Service wires the ports.
type Service struct {
	Store      ports.Store
	Users      ports.Users
	Broadcasts ports.Broadcasts
	Effects    ports.Effects
	// Payments is the Payment Service (GL-ADR-053); nil: top-ups are off.
	Payments ports.Payments
	// Packs is Cosmetics' side of a pack purchase (GL-ADR-057); nil: pack sales are off.
	Packs ports.Packs
	// Sagas runs the top-up and pack-purchase sagas (GL-ADR-054).
	Sagas *saga.Orchestrator
	// TopupReturnURL is the web page PayOS returns the buyer to.
	TopupReturnURL string
	Now            func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func fail(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ports.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, ports.ErrInactive):
		return ErrInactive
	case errors.Is(err, ports.ErrKeyConflict):
		return ErrConflict
	case errors.Is(err, ports.ErrInsufficient):
		return ErrInsufficient
	case errors.Is(err, ports.ErrNoVoucher):
		return ErrNoVoucher
	}
	return fmt.Errorf("%w: %v", ErrUnavailable, err)
}

func (s *Service) actor(ctx context.Context, p Principal) (uuid.UUID, error) {
	if p.Issuer == "" || p.Subject == "" {
		return uuid.Nil, ErrInvalid
	}
	id, err := s.Users.Resolve(ctx, p.Issuer, p.Subject)
	if err != nil {
		return uuid.Nil, fail(err)
	}
	return id, nil
}

// WalletView is the caller's balance and grant state.
type WalletView struct {
	Balance      int64
	ClaimedToday bool
	DailyGrant   int64
	Cap          int64
	NextGrantAt  time.Time
}

// Wallet reads the caller's simulated balance.
func (s *Service) Wallet(ctx context.Context, p Principal) (WalletView, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return WalletView{}, err
	}
	now := s.now()
	w, err := s.Store.Wallet(ctx, me, flares.DailyKey(now))
	if err != nil {
		return WalletView{}, fail(err)
	}
	return WalletView{Balance: w.Balance, ClaimedToday: w.ClaimedToday, DailyGrant: flares.DailyGrant, Cap: flares.BalanceCap,
		NextGrantAt: flares.NextGrant(now)}, nil
}

// ClaimDaily grants today's free credits (once per UTC day, up to the cap).
func (s *Service) ClaimDaily(ctx context.Context, p Principal) (ports.Grant, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return ports.Grant{}, err
	}
	now := s.now()
	g, err := s.Store.ClaimDaily(ctx, me, flares.DailyKey(now), flares.GrantAmount, now)
	return g, fail(err)
}

// Catalog lists the ACTIVE gifts.
func (s *Service) Catalog(ctx context.Context, p Principal) ([]ports.Gift, error) {
	if _, err := s.actor(ctx, p); err != nil {
		return nil, err
	}
	gs, err := s.Store.Gifts(ctx)
	return gs, fail(err)
}

// SendInput is a gift request from the HTTP adapter.
type SendInput struct {
	Principal
	Broadcast uuid.UUID
	Gift      uuid.UUID
	Quantity  int
	Key       string
	// UseVoucher sends the gift with one of the caller's free sends.
	UseVoucher bool
}

// Send charges the sender and records the gift. Retrying with the same key
// and request returns the first receipt (replay=true) without asking
// Broadcast Control again; the same key with another request is a conflict.
func (s *Service) Send(ctx context.Context, in SendInput) (ports.Receipt, bool, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return ports.Receipt{}, false, err
	}
	if err := flares.CheckKey(in.Key); err != nil {
		return ports.Receipt{}, false, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := flares.CheckQuantity(in.Quantity); err != nil {
		return ports.Receipt{}, false, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if in.UseVoucher && in.Quantity != 1 {
		return ports.Receipt{}, false, fmt.Errorf("%w: %v", ErrInvalid, ErrVoucherQty)
	}
	hash := flares.SendHash(in.Broadcast, in.Gift, in.Quantity, in.UseVoucher)
	// Replay first: a retry after the broadcast ended still gets its receipt.
	if prev, h, err := s.Store.ReceiptByKey(ctx, me, in.Key); err == nil {
		if string(h) != string(hash) {
			return ports.Receipt{}, false, ErrConflict
		}
		w, werr := s.Store.Wallet(ctx, me, "")
		prev.BalanceAfter = w.Balance
		return prev, true, fail(werr)
	} else if !errors.Is(err, ports.ErrNotFound) {
		return ports.Receipt{}, false, fail(err)
	}
	gift, err := s.Store.Gift(ctx, in.Gift)
	if err != nil {
		return ports.Receipt{}, false, fail(err)
	}
	// Broadcast Control decides, before (never inside) the transaction.
	pol, err := s.Broadcasts.GiftPolicy(ctx, in.Broadcast, me)
	if err != nil {
		return ports.Receipt{}, false, fail(err)
	}
	switch {
	case !pol.MayWatch:
		return ports.Receipt{}, false, ErrNotFound
	case pol.HostID == me:
		return ports.Receipt{}, false, fmt.Errorf("%w: %v", ErrInvalid, flares.ErrSelfGift)
	case !pol.Live:
		return ports.Receipt{}, false, ErrNotLive
	case !pol.GiftsEnabled:
		return ports.Receipt{}, false, ErrGiftsOff
	}
	r, replay, err := s.Store.Send(ctx, ports.SendInput{Sender: me, Recipient: pol.HostID, Broadcast: in.Broadcast,
		Generation: pol.Generation, Gift: gift, Quantity: in.Quantity, Key: in.Key, Hash: hash, Now: s.now(), UseVoucher: in.UseVoucher})
	return r, replay, fail(err)
}

// Receipts lists the caller's gifts, newest first.
func (s *Service) Receipts(ctx context.Context, p Principal, before *time.Time, beforeID *uuid.UUID, limit int) ([]ports.Receipt, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rs, err := s.Store.Receipts(ctx, me, before, beforeID, limit)
	return rs, fail(err)
}

// Refund reverses a send once (internal: support tooling).
func (s *Service) Refund(ctx context.Context, send, operator uuid.UUID) (ports.Receipt, error) {
	r, err := s.Store.Refund(ctx, send, operator, s.now())
	return r, fail(err)
}

// Reconcile reports ledger health.
func (s *Service) Reconcile(ctx context.Context) (ports.Reconciliation, error) {
	rep, err := s.Store.Reconcile(ctx)
	return rep, fail(err)
}

// SyncCatalog pins every catalog gift to its Cosmetics effect's current
// revision and adds the designer-listed gifts. Gifts whose effect is missing,
// retired or unlisted are retired here (sent gifts keep their receipts).
func (s *Service) SyncCatalog(ctx context.Context, c catalog.Catalog) (int, error) {
	effects, err := s.Effects.GiftEffects(ctx)
	if err != nil {
		return 0, fail(err)
	}
	bySlug := make(map[string]ports.GiftEffect, len(effects))
	for _, e := range effects {
		bySlug[e.Slug] = e
	}
	seeds := make([]ports.GiftSeed, 0, len(c.Gifts))
	for i, g := range c.Gifts {
		e, ok := bySlug[g.Effect]
		if !ok {
			obs.Logf(ctx, "flares: catalog: %s: gift effect %q is not published in Cosmetics; skipped", g.SKU, g.Effect)
			continue
		}
		seeds = append(seeds, ports.GiftSeed{SKU: g.SKU, NameEN: g.Name.EN, NameVI: g.Name.VI, Price: g.Price, Tier: g.Tier,
			Rarity: rarityOf(e), Sort: i, EffectItemID: e.ItemID, EffectRevision: e.Revision})
	}
	// Designer-made effects come with their own listing (price + tier); the
	// effect slug is the sku. They sort after the launch gifts.
	for i, e := range effects {
		if e.Origin != "DESIGNER" || e.Price == nil || e.Tier == nil {
			continue
		}
		if err := catalog.CheckDesignerGift(e.Slug, *e.Price, *e.Tier, e.NameEN, e.NameVI); err != nil {
			obs.Logf(ctx, "flares: catalog: designer gift %s skipped: %v", e.Slug, err)
			continue
		}
		seeds = append(seeds, ports.GiftSeed{SKU: e.Slug, NameEN: e.NameEN, NameVI: e.NameVI, Price: *e.Price, Tier: *e.Tier,
			Rarity: rarityOf(e), Sort: 1000 + i, EffectItemID: e.ItemID, EffectRevision: e.Revision})
	}
	n, err := s.Store.SyncGifts(ctx, seeds)
	return n, fail(err)
}

// rarityOf is the effect's rarity, COMMON when Cosmetics did not say.
func rarityOf(e ports.GiftEffect) string {
	switch e.Rarity {
	case "COMMON", "RARE", "EPIC", "LEGENDARY":
		return e.Rarity
	}
	return "COMMON"
}

// RunCatalogSync syncs at start-up, retrying until Cosmetics answers, then
// every interval so a new effect revision is picked up.
func (s *Service) RunCatalogSync(ctx context.Context, c catalog.Catalog, interval time.Duration) {
	wait := 2 * time.Second
	for {
		n, err := s.SyncCatalog(ctx, c)
		next := interval
		if err != nil {
			obs.Logf(ctx, "flares: catalog sync: %v (retry in %s)", err, wait)
			next = wait
			wait = min(wait*2, time.Minute)
		} else {
			wait = 2 * time.Second
			if n > 0 {
				obs.Logf(ctx, "flares: catalog sync: %d gift(s) changed", n)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(next):
		}
	}
}
