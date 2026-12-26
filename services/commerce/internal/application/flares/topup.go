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

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Top-up errors (mapped to HTTP by the adapter).
var (
	ErrCard         = errors.New("flares: card details are invalid")
	ErrCardExpired  = errors.New("flares: the card has expired")
	ErrCardDeclined = errors.New("flares: the card was declined")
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

// Refund reasons sent to the Payment Service (GL-ADR-058).
const (
	refundCompensation = "SAGA_COMPENSATION"
	refundLate         = "LATE_PAYMENT"
)

// closedState is the order state for an intent the saga is giving up on:
// money that was collected and is being returned makes the order REFUNDED.
func closedState(it ports.PaymentIntent) string {
	switch {
	case it.State == "REFUNDED", it.RefundState == "PENDING", it.RefundState == "SUCCEEDED":
		return coins.StateRefunded
	case it.State == "CANCELLED":
		return coins.StateCancelled
	case it.State == "EXPIRED":
		return coins.StateExpired
	}
	return coins.StateFailed
}

// unwind brings the order's intent to an end the order can close on: a
// PENDING intent is cancelled (Payment asks PayOS first, so a payment that
// already arrived comes back SUCCEEDED) and a SUCCEEDED one is refunded.
// Idempotent: each call to Payment is.
func (s *Service) unwind(ctx context.Context, d *topupData) error {
	if d.Intent.ID == uuid.Nil {
		return nil
	}
	if d.Intent.State == "PENDING" {
		it, err := s.Payments.CancelIntent(ctx, d.Intent.ID)
		if err != nil {
			return err
		}
		d.Intent = it
	}
	if d.Intent.State == "SUCCEEDED" && d.Intent.RefundState != "PENDING" && d.Intent.RefundState != "SUCCEEDED" {
		it, err := s.Payments.RefundIntent(ctx, d.Intent.ID, "topup:"+d.Order.String(), refundCompensation)
		if err != nil {
			return err
		}
		d.Intent = it
	}
	return nil
}

// TopupDefinition: attach the intent to the order → await the payment →
// credit the Coins. When a step fails (a refused payment, the 20-minute
// deadline), the failing step and then the earlier ones are compensated:
// the intent is cancelled or, if the money arrived after all, refunded, and
// the order is closed (CANCELLED, EXPIRED, FAILED or REFUNDED). Crediting
// is never given up (RetryForever): the buyer paid, the Coins are owed.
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
				if err := s.unwind(ctx, &d); err != nil {
					return err
				}
				_ = in.Encode(d)
				if st := closedState(d.Intent); st == coins.StateRefunded {
					_, err := s.Store.RefundedTopup(ctx, d.Order, refundCompensation)
					return err
				} else {
					_, err := s.Store.CloseTopup(ctx, d.Order, st)
					return err
				}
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
			// Also runs when this step fails at its deadline: the payment may
			// have arrived meanwhile (cancel answers SUCCEEDED) → refund.
			Compensate: func(ctx context.Context, in *saga.Instance) error {
				var d topupData
				if err := in.Decode(&d); err != nil {
					return err
				}
				err := s.unwind(ctx, &d)
				_ = in.Encode(d)
				return err
			},
		},
		{
			Name:         "credit_coins",
			MaxAttempts:  20,
			RetryForever: true,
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
	}, OnEnd: func(ctx context.Context, in *saga.Instance) {
		if in.State == saga.Completed {
			return
		}
		var d topupData
		if err := in.Decode(&d); err != nil {
			return
		}
		if in.State == saga.Failed {
			log.Printf("flares: topup %s: saga FAILED (%s): operator needed", d.Order, in.LastError)
			return
		}
		// Compensated: the first step's compensation closed the order; a
		// closed order is left as it is.
		_, _ = s.Store.CloseTopup(ctx, d.Order, coins.StateFailed)
	}}
}

// LateRefundSaga returns a payment that arrived after its order was closed
// (GL-ADR-058): the order never reopens; the money goes back.
const LateRefundSaga = "payrefund.v1"

type lateRefundData struct {
	Order  uuid.UUID `json:"order"`
	Intent uuid.UUID `json:"intent"`
}

// lateRefundID is the saga id of an intent's late refund (one per intent).
func lateRefundID(intent uuid.UUID) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("glitch:commerce:payrefund:"+intent.String()))
}

// LateRefundDefinition: ask Payment to refund (idempotent key late:<intent>)
// → mark the order REFUNDED. Neither step is ever given up: they retry with
// capped backoff and report STUCK (alert) instead.
func (s *Service) LateRefundDefinition() saga.Definition {
	decode := func(in *saga.Instance) (lateRefundData, error) {
		var d lateRefundData
		return d, in.Decode(&d)
	}
	return saga.Definition{Name: LateRefundSaga, Steps: []saga.Step{
		{
			Name: "request_refund", MaxAttempts: 20, RetryForever: true,
			Do: func(ctx context.Context, in *saga.Instance) saga.Outcome {
				d, err := decode(in)
				if err != nil {
					return saga.Fail(err)
				}
				it, err := s.Payments.RefundIntent(ctx, d.Intent, "late:"+d.Intent.String(), refundLate)
				if errors.Is(err, ports.ErrConflict) {
					// Not SUCCEEDED any more: already refunded is done.
					if it, gerr := s.Payments.GetIntent(ctx, d.Intent, false); gerr == nil && it.State == "REFUNDED" {
						return saga.Done()
					}
				}
				if err != nil {
					return saga.Retry(err)
				}
				if it.State != "REFUNDED" && it.RefundState != "PENDING" && it.RefundState != "SUCCEEDED" {
					return saga.Retry(fmt.Errorf("refund %s", strings.ToLower(it.RefundState)))
				}
				return saga.Done()
			},
		},
		{
			Name: "close_order", MaxAttempts: 20, RetryForever: true,
			Do: func(ctx context.Context, in *saga.Instance) saga.Outcome {
				d, err := decode(in)
				if err != nil {
					return saga.Fail(err)
				}
				if _, err := s.Store.RefundedTopup(ctx, d.Order, refundLate); err != nil {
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
		Description: topupDescPrefix + pkgShort(pkg), Purpose: "TOPUP", ReturnURL: s.TopupReturnURL + "?order=" + o.ID.String()}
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
		obs.Logf(ctx, "flares: topup %s: payment: %v", o.ID, err)
		return ports.TopupOrder{}, false, ErrUnavailable
	}
	if it.State == "FAILED" {
		_, _ = s.Store.CloseTopup(ctx, o.ID, coins.StateFailed)
		switch it.FailureCode {
		case "CARD_EXPIRED":
			return ports.TopupOrder{}, false, ErrCardExpired
		case "CARD_DECLINED", "INSUFFICIENT_FUNDS":
			return ports.TopupOrder{}, false, ErrCardDeclined
		case "PROVIDER_UNAVAILABLE":
			return ports.TopupOrder{}, false, ErrUnavailable
		}
		return ports.TopupOrder{}, false, ErrCard
	}
	// PENDING without a checkout link: PayOS did not answer in time; the
	// order is returned PENDING (the buyer's screen polls) and the saga
	// follows the intent the Payment Service is reconciling.
	if _, err := s.Sagas.Start(ctx, TopupSaga, o.ID, topupData{Order: o.ID, Intent: it}); err != nil {
		obs.Logf(ctx, "flares: topup %s: saga: %v", o.ID, err)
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
			obs.Logf(ctx, "flares: topup %s: confirm: %v", o.ID, err)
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
// request that created the intent never got that far). A payment that
// succeeds after the saga ended without crediting is refunded (late
// success, GL-ADR-058): a closed order never reopens.
func (s *Service) signal(ctx context.Context, order uuid.UUID, it ports.PaymentIntent) error {
	cur, err := s.Sagas.Store.Get(ctx, order)
	if errors.Is(err, saga.ErrNotFound) {
		if _, err := s.Sagas.Start(ctx, TopupSaga, order, topupData{Order: order, Intent: it}); err != nil {
			return err
		}
		return nil
	}
	if err != nil {
		return err
	}
	switch cur.State {
	case saga.Completed, saga.Compensated, saga.Failed:
		return s.afterEnd(ctx, order, it)
	}
	_, err = s.Sagas.Signal(ctx, order, func(raw json.RawMessage) (json.RawMessage, error) {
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

// afterEnd handles a payment event for an order whose saga has ended.
func (s *Service) afterEnd(ctx context.Context, order uuid.UUID, it ports.PaymentIntent) error {
	if it.State != "SUCCEEDED" || it.ID == uuid.Nil {
		return nil // a repeat, a refund confirmation, …: nothing to do
	}
	o, err := s.Store.TopupOrderByID(ctx, order)
	if err != nil {
		return err
	}
	switch o.State {
	case coins.StatePaid, coins.StateRefunded:
		return nil // credited, or its refund is already under way
	case coins.StatePending:
		obs.Logf(ctx, "flares: topup %s: payment succeeded but the saga ended with the order pending: operator needed", order)
		return nil
	}
	obs.Logf(ctx, "flares: topup %s: payment %s arrived after the order closed (%s): refunding", order, it.ID, o.State)
	_, err = s.Sagas.Start(ctx, LateRefundSaga, lateRefundID(it.ID), lateRefundData{Order: order, Intent: it.ID})
	return err
}

// SweepOrphanTopups finds PENDING orders whose request died before their
// saga started (older than 2 minutes, no saga): the intent is looked up by
// the order id and the saga started from it; an order Payment never heard
// of is closed FAILED. Returns how many it handled.
func (s *Service) SweepOrphanTopups(ctx context.Context, limit int) (int, error) {
	if s.Payments == nil || s.Sagas == nil {
		return 0, nil
	}
	orphans, err := s.Store.OrphanTopups(ctx, s.now().Add(-2*time.Minute), limit)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, o := range orphans {
		it, err := s.Payments.FindIntent(ctx, o.ID)
		switch {
		case errors.Is(err, ports.ErrNotFound):
			if _, err := s.Store.CloseTopup(ctx, o.ID, coins.StateFailed); err == nil {
				obs.Logf(ctx, "flares: topup %s: orphan without a payment: closed FAILED", o.ID)
				n++
			}
		case err != nil:
			obs.Logf(ctx, "flares: topup %s: orphan sweep: %v", o.ID, err) // next sweep
		default:
			if err := s.signal(ctx, o.ID, it); err == nil {
				obs.Logf(ctx, "flares: topup %s: orphan resumed from intent %s (%s)", o.ID, it.ID, it.State)
				n++
			}
		}
	}
	return n, nil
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
