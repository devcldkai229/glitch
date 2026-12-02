package flares

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/saga"
	"github.com/devcldkai229/glitch/services/commerce/internal/domain/coins"
	"github.com/devcldkai229/glitch/services/commerce/internal/domain/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

// Top-up errors (mapped to HTTP by the adapter).
var (
	ErrCard         = errors.New("flares: card details are invalid")
	ErrCardExpired  = errors.New("flares: the card has expired")
	ErrPayOSOff     = errors.New("flares: PayOS is not configured")
	ErrPaymentsOff  = errors.New("flares: payments are not configured")
	ErrNoVoucher    = errors.New("flares: no free send of this gift left")
	ErrVoucherQty   = errors.New("flares: a free send is one gift")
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

// TopupSaga is the saga type of a Coin top-up (GL-ADR-054).
const TopupSaga = "topup.v1"

// topupData is the saga state of one top-up (no card data: the card only
// passes through the request that created the intent).
type topupData struct {
	Order  uuid.UUID           `json:"order"`
	Intent ports.PaymentIntent `json:"intent"`
}

// paymentTimeout waits for a PayOS payment past its link lifetime.
const paymentTimeout = 20 * time.Minute

func finalOrderState(intentState string) string {
	switch intentState {
	case "CANCELLED":
		return coins.StateCancelled
	case "EXPIRED":
		return coins.StateExpired
	}
	return "FAILED"
}

// TopupDefinition: attach the intent to the order → await the payment →
// credit the Coins. Compensations: a payment that succeeded but could not be
// credited is refunded; the order is closed (and a pending intent cancelled).
func (s *Service) TopupDefinition() saga.Definition {
	return saga.Definition{Name: TopupSaga, Steps: []saga.Step{
		{
			Name: "attach_intent",
			Do: func(ctx context.Context, in *saga.Instance) saga.Outcome {
				var d topupData
				if err := in.Decode(&d); err != nil {
					return saga.Fail(err)
				}
				if d.Intent.ID == uuid.Nil {
					return saga.Done() // created from a callback: the order is already linked
				}
				if err := s.Store.AttachIntent(ctx, d.Order, d.Intent); err != nil {
					return saga.Retry(err)
				}
				return saga.Done()
			},
			Compensate: func(ctx context.Context, in *saga.Instance) error {
				var d topupData
				if err := in.Decode(&d); err != nil {
					return err
				}
				state := d.Intent.State
				if state == "PENDING" && d.Intent.ID != uuid.Nil {
					it, err := s.Payments.CancelIntent(ctx, d.Intent.ID)
					if err != nil {
						return err
					}
					state = it.State
				}
				_, err := s.Store.CloseTopup(ctx, d.Order, finalOrderState(state))
				return err
			},
		},
		{
			Name: "await_payment",
			Do: func(ctx context.Context, in *saga.Instance) saga.Outcome {
				var d topupData
				if err := in.Decode(&d); err != nil {
					return saga.Fail(err)
				}
				if d.Intent.State == "PENDING" && d.Intent.ID != uuid.Nil {
					// No event yet (or it was lost): ask Payment, which asks PayOS.
					if it, err := s.Payments.GetIntent(ctx, d.Intent.ID, true); err == nil {
						d.Intent = it
						_ = in.Encode(d)
					}
				}
				switch d.Intent.State {
				case "SUCCEEDED":
					return saga.Done()
				case "PENDING":
					return saga.Wait(s.now().Add(paymentTimeout))
				}
				return saga.Fail(fmt.Errorf("payment %s", strings.ToLower(d.Intent.State)))
			},
			Compensate: func(ctx context.Context, in *saga.Instance) error {
				var d topupData
				if err := in.Decode(&d); err != nil {
					return err
				}
				if d.Intent.State != "SUCCEEDED" {
					return nil
				}
				it, err := s.Payments.RefundIntent(ctx, d.Intent.ID)
				if err == nil {
					d.Intent = it
					_ = in.Encode(d)
				}
				return err
			},
		},
		{
			Name:        "credit_coins",
			MaxAttempts: 20,
			Do: func(ctx context.Context, in *saga.Instance) saga.Outcome {
				var d topupData
				if err := in.Decode(&d); err != nil {
					return saga.Fail(err)
				}
				if _, err := s.Store.SettleTopup(ctx, d.Order, s.now()); err != nil {
					return saga.Retry(err)
				}
				return saga.Done()
			},
		},
	}}
}

// Topup creates a top-up order and has the Payment Service collect it: a
// card is charged at once (the saga credits the Coins in the same request);
// PayOS returns a checkout link and the saga waits for the payment event.
// The same key and request return the same order.
func (s *Service) Topup(ctx context.Context, in TopupInput) (ports.TopupOrder, bool, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return ports.TopupOrder{}, false, err
	}
	if s.Payments == nil || s.Sagas == nil {
		return ports.TopupOrder{}, false, ErrPaymentsOff
	}
	if err := flares.CheckKey(in.Key); err != nil {
		return ports.TopupOrder{}, false, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	pkg, ok := coins.PackageByCode(in.Package)
	if !ok {
		return ports.TopupOrder{}, false, fmt.Errorf("%w: %v", ErrInvalid, coins.ErrPackage)
	}
	if in.Method != coins.MethodCard && in.Method != coins.MethodPayOS {
		return ports.TopupOrder{}, false, fmt.Errorf("%w: %v", ErrInvalid, coins.ErrMethod)
	}
	now := s.now()
	ti := ports.TopupInput{User: me, Package: pkg.Code, Coins: pkg.Coins, AmountVND: pkg.AmountVND, Method: in.Method,
		Key: in.Key, Hash: coins.RequestHash(pkg.Code, in.Method), Now: now}
	o, replay, err := s.Store.CreateTopup(ctx, ti)
	if err != nil {
		return ports.TopupOrder{}, false, fail(err)
	}
	if o.State != coins.StatePending || o.PaymentIntentID != nil {
		return o, replay, nil
	}
	req := ports.PaymentRequest{OrderID: o.ID, Payer: me, AmountVND: o.AmountVND, Method: in.Method,
		Description: topupDescPrefix + pkgShort(pkg), ReturnURL: s.TopupReturnURL + "?order=" + o.ID.String()}
	if in.Method == coins.MethodCard {
		req.Card = &ports.CardDetails{Number: in.Card.Number, CVC: in.Card.CVC, Name: in.Card.Name, Expiry: in.Card.Expiry}
	}
	it, err := s.Payments.CreateIntent(ctx, req)
	switch {
	case errors.Is(err, ports.ErrPayOSOff):
		_, _ = s.Store.CloseTopup(ctx, o.ID, "FAILED")
		return ports.TopupOrder{}, false, ErrPayOSOff
	case err != nil:
		// Unknown outcome (timeout): the order stays PENDING; if Payment did
		// create the intent, its event starts the saga (PaymentEvent).
		log.Printf("flares: topup %s: payment: %v", o.ID, err)
		return ports.TopupOrder{}, false, ErrUnavailable
	}
	if it.State == "FAILED" {
		_, _ = s.Store.CloseTopup(ctx, o.ID, "FAILED")
		if it.FailureCode == "CARD_EXPIRED" {
			return ports.TopupOrder{}, false, ErrCardExpired
		}
		return ports.TopupOrder{}, false, ErrCard
	}
	if _, err := s.Sagas.Start(ctx, TopupSaga, o.ID, topupData{Order: o.ID, Intent: it}); err != nil {
		log.Printf("flares: topup %s: saga: %v", o.ID, err)
	}
	if o, err = s.Store.TopupOrder(ctx, me, o.ID); err != nil {
		return o, replay, fail(err)
	}
	if o.State == coins.StatePaid {
		w, werr := s.Store.Wallet(ctx, me, "")
		o.Balance = w.Balance
		return o, replay, fail(werr)
	}
	return o, replay, nil
}

// Confirm is the buyer back from PayOS: Payment re-reads PayOS (never the
// browser) and the saga moves on; the order is returned as it now stands.
func (s *Service) Confirm(ctx context.Context, p Principal, order uuid.UUID) (ports.TopupOrder, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return ports.TopupOrder{}, err
	}
	o, err := s.Store.TopupOrder(ctx, me, order)
	if err != nil {
		return ports.TopupOrder{}, fail(err)
	}
	if o.State == coins.StatePending && o.PaymentIntentID != nil && s.Payments != nil && s.Sagas != nil {
		it, err := s.Payments.GetIntent(ctx, *o.PaymentIntentID, true)
		if err != nil {
			return ports.TopupOrder{}, ErrUnavailable
		}
		if err := s.signal(ctx, o.ID, it); err != nil {
			log.Printf("flares: topup %s: confirm: %v", o.ID, err)
		}
		if o, err = s.Store.TopupOrder(ctx, me, order); err != nil {
			return o, fail(err)
		}
	}
	if o.State == coins.StatePaid {
		w, werr := s.Store.Wallet(ctx, me, "")
		o.Balance = w.Balance
		return o, fail(werr)
	}
	return o, nil
}

// signal hands a payment state to the order's saga (starting it when the
// request that created the intent never got that far).
func (s *Service) signal(ctx context.Context, order uuid.UUID, it ports.PaymentIntent) error {
	if _, err := s.Sagas.Store.Get(ctx, order); errors.Is(err, saga.ErrNotFound) {
		if _, err := s.Sagas.Start(ctx, TopupSaga, order, topupData{Order: order, Intent: it}); err != nil {
			return err
		}
		return nil
	}
	_, err := s.Sagas.Signal(ctx, order, func(raw json.RawMessage) (json.RawMessage, error) {
		var d topupData
		if err := json.Unmarshal(raw, &d); err != nil {
			return nil, err
		}
		if d.Intent.ID == uuid.Nil || d.Intent.ID == it.ID {
			d.Intent = it
		}
		return json.Marshal(d)
	})
	return err
}

// PaymentEvent is a Payment Service event for one of our orders (at least
// once; idempotent through the saga).
func (s *Service) PaymentEvent(ctx context.Context, ownerRef string, it ports.PaymentIntent) error {
	order, err := uuid.Parse(ownerRef)
	if err != nil || s.Sagas == nil {
		return nil // not ours to act on: acknowledge
	}
	return s.signal(ctx, order, it)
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
