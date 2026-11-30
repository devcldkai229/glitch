package flares

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/commerce/internal/domain/coins"
	"github.com/devcldkai229/glitch/services/commerce/internal/domain/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

// Top-up errors (mapped to HTTP by the adapter).
var (
	ErrCard         = errors.New("flares: card details are invalid")
	ErrCardExpired  = errors.New("flares: the card has expired")
	ErrPayOSOff     = errors.New("flares: PayOS is not configured")
	ErrNoVoucher    = errors.New("flares: no free send of this gift left")
	ErrVoucherQty   = errors.New("flares: a free send is one gift")
	topupLinkTTL    = 15 * time.Minute
	topupDescPrefix = "GLITCH COIN "
)

// OfferView is the top-up screen.
type OfferView struct {
	Packages          []coins.Package
	FirstBonusPercent int
	First             bool
	WelcomeGift       *ports.Gift
	PayOS             bool
}

// TopupOffer lists the packages and whether the first top-up bonus applies.
func (s *Service) TopupOffer(ctx context.Context, p Principal) (OfferView, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return OfferView{}, err
	}
	off, err := s.Store.TopupOffer(ctx, me)
	if err != nil {
		return OfferView{}, fail(err)
	}
	return OfferView{Packages: coins.Packages, FirstBonusPercent: off.FirstBonusPercent, First: off.First,
		WelcomeGift: off.WelcomeGift, PayOS: s.Payments != nil}, nil
}

// TopupInput is a top-up request from the HTTP adapter.
type TopupInput struct {
	Principal
	Package string
	Method  string
	Card    coins.CardInput
	Key     string
}

// Topup creates a top-up. A card payment is simulated and settles at once;
// PayOS returns a checkout link and settles on Confirm. The same key and
// request returns the same order.
func (s *Service) Topup(ctx context.Context, in TopupInput) (ports.TopupOrder, bool, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return ports.TopupOrder{}, false, err
	}
	if err := flares.CheckKey(in.Key); err != nil {
		return ports.TopupOrder{}, false, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	pkg, ok := coins.PackageByCode(in.Package)
	if !ok {
		return ports.TopupOrder{}, false, fmt.Errorf("%w: %v", ErrInvalid, coins.ErrPackage)
	}
	now := s.now()
	ti := ports.TopupInput{User: me, Package: pkg.Code, Coins: pkg.Coins, AmountVND: pkg.AmountVND, Method: in.Method,
		Key: in.Key, Hash: coins.RequestHash(pkg.Code, in.Method), Now: now}
	switch in.Method {
	case coins.MethodCard:
		card, err := coins.CheckCard(in.Card, now)
		if errors.Is(err, coins.ErrExpired) {
			return ports.TopupOrder{}, false, ErrCardExpired
		}
		if err != nil {
			return ports.TopupOrder{}, false, ErrCard
		}
		ti.CardBrand, ti.CardLast4 = card.Brand, card.Last4
	case coins.MethodPayOS:
		if s.Payments == nil {
			return ports.TopupOrder{}, false, ErrPayOSOff
		}
	default:
		return ports.TopupOrder{}, false, fmt.Errorf("%w: %v", ErrInvalid, coins.ErrMethod)
	}
	o, replay, err := s.Store.CreateTopup(ctx, ti)
	if err != nil {
		return ports.TopupOrder{}, false, fail(err)
	}
	if o.State != coins.StatePending {
		return o, replay, nil
	}
	if in.Method == coins.MethodCard {
		// Simulated card network: the charge always succeeds.
		o, err = s.Store.SettleTopup(ctx, o.ID, now)
		return o, replay, fail(err)
	}
	if o.CheckoutURL != "" {
		return o, replay, nil
	}
	// PayOS: the link is created outside any transaction, then attached.
	code := orderCode(now)
	ret := s.TopupReturnURL + "?order=" + o.ID.String()
	url, err := s.Payments.CreateLink(ctx, code, o.AmountVND, topupDescPrefix+pkgShort(pkg), ret, ret, now.Add(topupLinkTTL))
	if err != nil {
		log.Printf("flares: topup %s: payos link: %v", o.ID, err)
		return ports.TopupOrder{}, false, ErrUnavailable
	}
	if err := s.Store.AttachCheckout(ctx, o.ID, code, url); err != nil {
		return ports.TopupOrder{}, false, fail(err)
	}
	o, err = s.Store.TopupOrder(ctx, me, o.ID)
	return o, replay, fail(err)
}

// Confirm reads a PayOS order's status from PayOS (never from the browser)
// and settles it when paid.
func (s *Service) Confirm(ctx context.Context, p Principal, order uuid.UUID) (ports.TopupOrder, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return ports.TopupOrder{}, err
	}
	o, err := s.Store.TopupOrder(ctx, me, order)
	if err != nil {
		return ports.TopupOrder{}, fail(err)
	}
	if o.State != coins.StatePending || o.Method != coins.MethodPayOS || o.ProviderOrderCode == nil {
		if o.State == coins.StatePaid {
			w, werr := s.Store.Wallet(ctx, me, "")
			o.Balance = w.Balance
			return o, fail(werr)
		}
		return o, nil
	}
	if s.Payments == nil {
		return ports.TopupOrder{}, ErrPayOSOff
	}
	status, err := s.Payments.LinkStatus(ctx, *o.ProviderOrderCode)
	if err != nil {
		return ports.TopupOrder{}, ErrUnavailable
	}
	switch status {
	case "PAID":
		o, err = s.Store.SettleTopup(ctx, o.ID, s.now())
	case "CANCELLED":
		o, err = s.Store.CloseTopup(ctx, o.ID, coins.StateCancelled)
	case "EXPIRED":
		o, err = s.Store.CloseTopup(ctx, o.ID, coins.StateExpired)
	}
	return o, fail(err)
}

// TopupOrder reads one of the caller's orders.
func (s *Service) TopupOrder(ctx context.Context, p Principal, order uuid.UUID) (ports.TopupOrder, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return ports.TopupOrder{}, err
	}
	o, err := s.Store.TopupOrder(ctx, me, order)
	return o, fail(err)
}

// Vouchers lists the caller's free gift sends.
func (s *Service) Vouchers(ctx context.Context, p Principal) ([]ports.Voucher, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return nil, err
	}
	v, err := s.Store.Vouchers(ctx, me)
	return v, fail(err)
}

// orderCode is a PayOS order code: milliseconds and a random suffix, well
// below 2^53 (UNIQUE in the store catches the rare collision).
func orderCode(now time.Time) int64 {
	var b [2]byte
	_, _ = rand.Read(b[:])
	return (now.UnixMilli()%1_000_000_000_000)*1000 + int64(binary.BigEndian.Uint16(b[:])%1000)
}

// pkgShort fits the PayOS description limit (25 characters).
func pkgShort(p coins.Package) string { return fmt.Sprintf("%d", p.Coins) }
