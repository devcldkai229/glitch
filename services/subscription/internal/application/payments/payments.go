// Package payments pays invoices (GL-ADR-028) through the Payment Service
// (GL-ADR-059): Subscription decides who may pay which invoice and with
// which saved card; the Payment Service collects the money (simulated
// cards, PayOS links) and keeps the card vault.
//
// Each attempt is an order; its money is a payment intent (owner_ref =
// attempt id) driven by the saga invoicepay.v1:
//
//	create_intent → await_payment → apply_invoice
//
// apply_invoice locks the subscription and the invoice and applies the
// payment once. An invoice that is no longer open (another attempt paid it
// first, it was voided) fails the step and the compensation refunds this
// attempt's money: an invoice is paid at most once. A payment confirmed
// after its attempt closed is refunded too (payrefund.v1): a closed attempt
// never reopens.
package payments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/saga"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/access"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/settle"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Providers.
const (
	ProviderPayOS = "PAYOS"
	ProviderCard  = "CARD"
)

// Saga types (GL-ADR-054, 059).
const (
	InvoicePaySaga = "invoicepay.v1"
	LateRefundSaga = "payrefund.v1"
)

// paymentTimeout waits for a PayOS payment past its link lifetime.
const paymentTimeout = 20 * time.Minute

// Errors surfaced to the client (field-level for the card form).
var (
	ErrCardNumber = errors.New("payments: invalid card number")
	ErrCardExpiry = errors.New("payments: card expired")
	ErrCardCVC    = errors.New("payments: invalid security code")
	ErrCardHolder = errors.New("payments: invalid holder name")
	ErrDeclined   = errors.New("payments: card declined")
	ErrFunds      = errors.New("payments: insufficient funds")
	ErrNotPayable = errors.New("payments: invoice is not open")
	ErrNoProvider = errors.New("payments: provider not configured")
	// ErrKeyReused: the same Idempotency-Key with another provider or card.
	ErrKeyReused = errors.New("payments: idempotency key used for another payment")
)

// Handler owns payment use cases.
type Handler struct {
	Users     ports.UserResolver
	Community ports.CommunityAuthz
	Subs      ports.SubscriptionStore
	Store     ports.PaymentStore
	Payments  ports.Payments // the Payment Service
	Sagas     *saga.Orchestrator
	// ReturnURL is the web page PayOS sends the payer back to (?payment=…).
	ReturnURL string
	Now       func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

func (h *Handler) ready() error {
	if h.Payments == nil || h.Sagas == nil {
		return ErrNoProvider
	}
	return nil
}

// Principal is the caller.
type Principal struct{ Issuer, Subject string }

// Subscriber names the account that pays.
type Subscriber struct {
	Type string // USER | COMMUNITY
	ID   uuid.UUID
}

func (h *Handler) authorize(ctx context.Context, p Principal, s Subscriber, mode access.Mode) (uuid.UUID, error) {
	actor, err := access.Actor(ctx, h.Users, p.Issuer, p.Subject)
	if err != nil {
		return uuid.Nil, err
	}
	if s.Type != "USER" && s.Type != "COMMUNITY" || s.ID == uuid.Nil {
		return uuid.Nil, apperrors.ErrInvalidInput
	}
	if err := access.Subscriber(ctx, h.Community, actor, s.Type, s.ID, mode); err != nil {
		return uuid.Nil, err
	}
	return actor, nil
}

func paymentErr(err error) error {
	var fe ports.CardFieldError
	switch {
	case errors.As(err, &fe):
		switch fe.Field {
		case "expiry":
			return ErrCardExpiry
		case "cvc":
			return ErrCardCVC
		case "holder_name":
			return ErrCardHolder
		}
		return ErrCardNumber
	case errors.Is(err, ports.ErrNotFound):
		return apperrors.ErrNotFound
	case errors.Is(err, ports.ErrPaymentConflict):
		return apperrors.ErrConflict
	case errors.Is(err, ports.ErrPaymentUnavailable):
		return apperrors.ErrUnavailable
	}
	return err
}

// ---- cards (the Payment Service's vault; Subscription authorises) ----

// AddCardInput is the form (the number and CVC pass through once).
type AddCardInput struct {
	Principal
	Subscriber
	Card ports.CardForm
}

// AddCard saves a card; saving the same card again returns it.
func (h *Handler) AddCard(ctx context.Context, in AddCardInput) (ports.PaymentMethod, error) {
	if _, err := h.authorize(ctx, in.Principal, in.Subscriber, access.Manage); err != nil {
		return ports.PaymentMethod{}, err
	}
	if h.Payments == nil {
		return ports.PaymentMethod{}, ErrNoProvider
	}
	m, err := h.Payments.AddMethod(ctx, in.Type, in.ID, in.Card)
	return m, paymentErr(err)
}

// ListCards lists the subscriber's saved cards.
func (h *Handler) ListCards(ctx context.Context, p Principal, s Subscriber) ([]ports.PaymentMethod, error) {
	if _, err := h.authorize(ctx, p, s, access.Manage); err != nil {
		return nil, err
	}
	if h.Payments == nil {
		return nil, ErrNoProvider
	}
	list, err := h.Payments.ListMethods(ctx, s.Type, s.ID)
	return list, paymentErr(err)
}

func (h *Handler) ownCard(ctx context.Context, p Principal, id uuid.UUID) (ports.PaymentMethod, error) {
	if h.Payments == nil {
		return ports.PaymentMethod{}, ErrNoProvider
	}
	m, err := h.Payments.GetMethod(ctx, id)
	if err != nil {
		return ports.PaymentMethod{}, paymentErr(err)
	}
	if _, err := h.authorize(ctx, p, Subscriber{Type: m.SubscriberType, ID: m.SubscriberID}, access.Manage); err != nil {
		if errors.Is(err, apperrors.ErrForbidden) {
			return ports.PaymentMethod{}, apperrors.ErrNotFound // do not reveal other people's cards
		}
		return ports.PaymentMethod{}, err
	}
	return m, nil
}

// RemoveCard deletes a saved card.
func (h *Handler) RemoveCard(ctx context.Context, p Principal, id uuid.UUID) error {
	if _, err := h.ownCard(ctx, p, id); err != nil {
		return err
	}
	return paymentErr(h.Payments.RemoveMethod(ctx, id))
}

// SetDefaultCard picks the card used for renewals.
func (h *Handler) SetDefaultCard(ctx context.Context, p Principal, id uuid.UUID) error {
	if _, err := h.ownCard(ctx, p, id); err != nil {
		return err
	}
	return paymentErr(h.Payments.SetDefaultMethod(ctx, id))
}

// ---- checkout ----

// CheckoutInput pays one invoice.
type CheckoutInput struct {
	Principal
	InvoiceID       uuid.UUID
	Provider        string
	PaymentMethodID *uuid.UUID // CARD
	IdempotencyKey  uuid.UUID
}

// Checkout starts an attempt and its saga: a saved card is charged within
// the request; PayOS returns the checkout link (or, when PayOS is slow, a
// PENDING attempt the payer's screen polls). A retried request returns the
// attempt it made; the same key with another provider or card is refused.
func (h *Handler) Checkout(ctx context.Context, in CheckoutInput) (ports.PaymentAttempt, error) {
	if in.InvoiceID == uuid.Nil || in.IdempotencyKey == uuid.Nil || (in.Provider != ProviderPayOS && in.Provider != ProviderCard) {
		return ports.PaymentAttempt{}, apperrors.ErrInvalidInput
	}
	inv, err := h.Subs.GetInvoice(ctx, in.InvoiceID)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.PaymentAttempt{}, apperrors.ErrNotFound
	}
	if err != nil {
		return ports.PaymentAttempt{}, err
	}
	actor, err := h.authorize(ctx, in.Principal, Subscriber{Type: inv.SubscriberType, ID: inv.SubscriberID}, access.Manage)
	if err != nil {
		if errors.Is(err, apperrors.ErrForbidden) {
			return ports.PaymentAttempt{}, apperrors.ErrNotFound
		}
		return ports.PaymentAttempt{}, err
	}
	if err := h.ready(); err != nil {
		return ports.PaymentAttempt{}, err
	}
	if prev, err := h.Store.FindAttempt(ctx, inv.ID, in.IdempotencyKey); err == nil {
		if prev.Provider != in.Provider || !sameID(prev.PaymentMethodID, in.PaymentMethodID) {
			return ports.PaymentAttempt{}, ErrKeyReused
		}
		return prev, outcomeErr(prev)
	} else if !errors.Is(err, ports.ErrNotFound) {
		return ports.PaymentAttempt{}, err
	}
	if inv.Status != "ISSUED" {
		return ports.PaymentAttempt{}, ErrNotPayable
	}
	if in.Provider == ProviderPayOS {
		if inv.Currency != "VND" {
			return ports.PaymentAttempt{}, ErrNotPayable // PayOS settles VND only
		}
		if open, err := h.Store.OpenLink(ctx, inv.ID, h.now()); err != nil {
			return ports.PaymentAttempt{}, err
		} else if open != nil {
			return *open, nil // one live link per invoice
		}
	} else {
		if in.PaymentMethodID == nil {
			return ports.PaymentAttempt{}, apperrors.ErrInvalidInput
		}
		m, err := h.Payments.GetMethod(ctx, *in.PaymentMethodID)
		if err != nil || m.SubscriberType != inv.SubscriberType || m.SubscriberID != inv.SubscriberID {
			if err != nil && !errors.Is(err, ports.ErrNotFound) {
				return ports.PaymentAttempt{}, paymentErr(err)
			}
			return ports.PaymentAttempt{}, apperrors.ErrNotFound
		}
	}
	return h.pay(ctx, inv, in.Provider, in.PaymentMethodID, &actor, in.IdempotencyKey)
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// pay records the attempt and runs its saga as far as it goes now.
func (h *Handler) pay(ctx context.Context, inv ports.Invoice, provider string, method *uuid.UUID, actor *uuid.UUID, key uuid.UUID) (ports.PaymentAttempt, error) {
	now := h.now()
	a, _, err := h.Store.CreateAttempt(ctx, ports.PaymentAttempt{
		ID: uuid.Must(uuid.NewV7()), InvoiceID: inv.ID, Provider: provider, PaymentMethodID: method,
		AmountMinor: inv.TotalMinor, Currency: inv.Currency, IdempotencyKey: key, ActorUserID: actor, CreatedAt: now,
	})
	if err != nil {
		return ports.PaymentAttempt{}, err
	}
	if a.Status == "PENDING" {
		if _, err := h.Sagas.Start(ctx, InvoicePaySaga, a.ID, h.sagaData(inv, a)); err != nil {
			obs.Logf(ctx, "payments: attempt %s: saga: %v", a.ID, err) // the orphan sweep resumes it
		}
		if a, err = h.Store.GetAttempt(ctx, a.ID); err != nil {
			return ports.PaymentAttempt{}, err
		}
	}
	return a, outcomeErr(a)
}

// failureCode is the attempt's code for an intent's (the codes the web
// client already knows).
func failureCode(it ports.PaymentIntent) string {
	switch it.FailureCode {
	case "CARD_DECLINED":
		return "card_declined"
	case "CARD_EXPIRED":
		return "expired_card"
	case "INSUFFICIENT_FUNDS":
		return "insufficient_funds"
	case "":
		return strings.ToLower(it.State)
	}
	return strings.ToLower(it.FailureCode)
}

func outcomeErr(a ports.PaymentAttempt) error {
	switch a.FailureCode {
	case "card_declined", "expired_card":
		return ErrDeclined
	case "insufficient_funds":
		return ErrFunds
	}
	return nil
}

func description(inv ports.Invoice) string {
	d := "GLITCH " + inv.Number
	if len(d) > 25 {
		d = d[:25]
	}
	return d
}

// payData is the saga state of one attempt (no card data).
type payData struct {
	Attempt      uuid.UUID           `json:"attempt"`
	Invoice      uuid.UUID           `json:"invoice"`
	Request      ports.IntentRequest `json:"request"`
	Intent       ports.PaymentIntent `json:"intent"`
	RefundReason string              `json:"refund_reason,omitempty"`
}

func (h *Handler) sagaData(inv ports.Invoice, a ports.PaymentAttempt) payData {
	payer := inv.SubscriberID
	if a.ActorUserID != nil {
		payer = *a.ActorUserID
	}
	return payData{Attempt: a.ID, Invoice: inv.ID, Request: ports.IntentRequest{
		AttemptID: a.ID, Payer: payer, AmountMinor: a.AmountMinor, Method: a.Provider, Description: description(inv),
		ReturnURL: h.ReturnURL + "?payment=" + a.ID.String(), PaymentMethodID: a.PaymentMethodID,
		HolderType: inv.SubscriberType, HolderID: inv.SubscriberID,
	}}
}

// closedStatus is the attempt status for an intent the saga gives up on.
func closedStatus(it ports.PaymentIntent) string {
	switch {
	case it.State == "REFUNDED", it.RefundState == "PENDING", it.RefundState == "SUCCEEDED":
		return "REFUNDED"
	case it.State == "CANCELLED":
		return "CANCELLED"
	case it.State == "EXPIRED":
		return "EXPIRED"
	}
	return "FAILED"
}

// unwind cancels a PENDING intent (a payment that already arrived comes back
// SUCCEEDED) and refunds a SUCCEEDED one. Idempotent.
func (h *Handler) unwind(ctx context.Context, d *payData) error {
	if d.Intent.ID == uuid.Nil {
		return nil
	}
	if d.Intent.State == "PENDING" {
		it, err := h.Payments.CancelIntent(ctx, d.Intent.ID)
		if err != nil {
			return err
		}
		d.Intent = it
	}
	if d.Intent.State == "SUCCEEDED" && d.Intent.RefundState != "PENDING" && d.Intent.RefundState != "SUCCEEDED" {
		reason := d.RefundReason
		if reason == "" {
			reason = "SAGA_COMPENSATION"
		}
		it, err := h.Payments.RefundIntent(ctx, d.Intent.ID, "invoice-attempt:"+d.Attempt.String(), reason)
		if err != nil {
			return err
		}
		d.Intent = it
	}
	return nil
}

// InvoicePayDefinition is the attempt's saga (see the package comment).
func (h *Handler) InvoicePayDefinition() saga.Definition {
	decode := func(in *saga.Instance) (payData, error) {
		var d payData
		return d, in.Decode(&d)
	}
	return saga.Definition{Name: InvoicePaySaga, Steps: []saga.Step{
		{
			Name: "create_intent",
			Do: func(ctx context.Context, in *saga.Instance) saga.Outcome {
				d, err := decode(in)
				if err != nil {
					return saga.Fail(err)
				}
				if d.Intent.ID == uuid.Nil {
					it, err := h.Payments.CreateIntent(ctx, d.Request)
					switch {
					case errors.Is(err, ports.ErrPaymentConflict):
						return saga.Fail(err)
					case err != nil:
						// Unknown outcome: the intent is idempotent on the attempt id.
						return saga.Retry(err)
					}
					d.Intent = it
					_ = in.Encode(d)
				}
				if err := h.Store.SetAttemptIntent(ctx, d.Attempt, d.Intent, h.now()); err != nil {
					return saga.Retry(err)
				}
				if d.Intent.State == "FAILED" {
					return saga.Fail(fmt.Errorf("payment failed: %s", d.Intent.FailureCode))
				}
				return saga.Done()
			},
			// Closes the attempt last: cancel or refund the intent, then the
			// attempt's status follows where the money is.
			Compensate: func(ctx context.Context, in *saga.Instance) error {
				d, err := decode(in)
				if err != nil {
					return err
				}
				if err := h.unwind(ctx, &d); err != nil {
					return err
				}
				_ = in.Encode(d)
				now := h.now()
				switch st := closedStatus(d.Intent); st {
				case "REFUNDED":
					reason := d.RefundReason
					if reason == "" {
						reason = "SAGA_COMPENSATION"
					}
					return h.Store.RefundedAttempt(ctx, d.Attempt, reason, now)
				case "FAILED":
					_, err := h.Store.SettleAttempt(ctx, d.Attempt, st, failureCode(d.Intent), now)
					return err
				default:
					_, err := h.Store.SettleAttempt(ctx, d.Attempt, st, strings.ToLower(st), now)
					return err
				}
			},
		},
		{
			Name: "await_payment",
			Do: func(ctx context.Context, in *saga.Instance) saga.Outcome {
				d, err := decode(in)
				if err != nil {
					return saga.Fail(err)
				}
				if d.Intent.State == "PENDING" {
					if it, err := h.Payments.GetIntent(ctx, d.Intent.ID, true); err == nil {
						d.Intent = it
						_ = in.Encode(d)
						if it.CheckoutURL != "" {
							_ = h.Store.SetAttemptIntent(ctx, d.Attempt, it, h.now())
						}
					}
				}
				switch d.Intent.State {
				case "SUCCEEDED":
					return saga.Done()
				case "PENDING":
					return saga.Wait(h.now().Add(paymentTimeout))
				}
				return saga.Fail(fmt.Errorf("payment %s", strings.ToLower(d.Intent.State)))
			},
			// Also at the deadline: a payment that arrived meanwhile is refunded.
			Compensate: func(ctx context.Context, in *saga.Instance) error {
				d, err := decode(in)
				if err != nil {
					return err
				}
				err = h.unwind(ctx, &d)
				_ = in.Encode(d)
				return err
			},
		},
		{
			Name: "apply_invoice", MaxAttempts: 20, RetryForever: true,
			Do: func(ctx context.Context, in *saga.Instance) saga.Outcome {
				d, err := decode(in)
				if err != nil {
					return saga.Fail(err)
				}
				a, err := h.Store.GetAttempt(ctx, d.Attempt)
				if err != nil {
					return saga.Retry(err)
				}
				now := h.now()
				applied, err := h.Store.ApplyAttempt(ctx, a, now, settle.Decide(settle.Succeeded, now))
				if err != nil {
					return saga.Retry(err)
				}
				if !applied {
					// The invoice was paid by another attempt or closed: this
					// money goes back (an invoice is paid once).
					d.RefundReason = "DUPLICATE_PAYMENT"
					_ = in.Encode(d)
					return saga.Fail(errors.New("invoice no longer open"))
				}
				return saga.Done()
			},
			// The failing step itself has nothing to undo (applied=false
			// changed nothing); await_payment's compensation refunds.
		},
	}, OnEnd: func(ctx context.Context, in *saga.Instance) {
		if in.State == saga.Failed {
			d, _ := decode(in)
			log.Printf("payments: attempt %s: saga FAILED (%s): operator needed", d.Attempt, in.LastError)
		}
	}}
}

type lateData struct {
	Attempt uuid.UUID `json:"attempt"`
	Intent  uuid.UUID `json:"intent"`
}

func lateRefundID(intent uuid.UUID) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("glitch:subscription:payrefund:"+intent.String()))
}

// LateRefundDefinition refunds a payment confirmed after its attempt closed
// (key late:<intent>), then marks the attempt REFUNDED. Never given up.
func (h *Handler) LateRefundDefinition() saga.Definition {
	decode := func(in *saga.Instance) (lateData, error) {
		var d lateData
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
				it, err := h.Payments.RefundIntent(ctx, d.Intent, "late:"+d.Intent.String(), "LATE_PAYMENT")
				if errors.Is(err, ports.ErrPaymentConflict) {
					if got, gerr := h.Payments.GetIntent(ctx, d.Intent, false); gerr == nil && got.State == "REFUNDED" {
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
			Name: "close_attempt", MaxAttempts: 20, RetryForever: true,
			Do: func(ctx context.Context, in *saga.Instance) saga.Outcome {
				d, err := decode(in)
				if err != nil {
					return saga.Fail(err)
				}
				if err := h.Store.RefundedAttempt(ctx, d.Attempt, "LATE_PAYMENT", h.now()); err != nil {
					return saga.Retry(err)
				}
				return saga.Done()
			},
		},
	}}
}

// PaymentEvent is a Payment Service event for one of our attempts (at least
// once; idempotent through the sagas).
func (h *Handler) PaymentEvent(ctx context.Context, ownerRef string, it ports.PaymentIntent) error {
	attempt, err := uuid.Parse(ownerRef)
	if err != nil || h.Sagas == nil {
		return nil // not ours to act on: acknowledge
	}
	return h.signal(ctx, attempt, it)
}

// signal hands an intent's state to the attempt's saga, starting it when the
// request that created the attempt died first; a payment that succeeds
// after the saga ended without applying it is refunded.
func (h *Handler) signal(ctx context.Context, attempt uuid.UUID, it ports.PaymentIntent) error {
	cur, err := h.Sagas.Store.Get(ctx, attempt)
	if errors.Is(err, saga.ErrNotFound) {
		a, err := h.Store.GetAttempt(ctx, attempt)
		if err != nil {
			return err
		}
		inv, err := h.Subs.GetInvoice(ctx, a.InvoiceID)
		if err != nil {
			return err
		}
		d := h.sagaData(inv, a)
		d.Intent = it
		_, err = h.Sagas.Start(ctx, InvoicePaySaga, attempt, d)
		return err
	}
	if err != nil {
		return err
	}
	switch cur.State {
	case saga.Completed, saga.Compensated, saga.Failed:
		if it.State != "SUCCEEDED" || it.ID == uuid.Nil {
			return nil
		}
		a, err := h.Store.GetAttempt(ctx, attempt)
		if err != nil {
			return err
		}
		switch a.Status {
		case "SUCCEEDED", "REFUNDED":
			return nil
		case "PENDING":
			obs.Logf(ctx, "payments: attempt %s: payment succeeded but the saga ended with the attempt pending: operator needed", attempt)
			return nil
		}
		obs.Logf(ctx, "payments: attempt %s: payment %s arrived after the attempt closed (%s): refunding", attempt, it.ID, a.Status)
		_, err = h.Sagas.Start(ctx, LateRefundSaga, lateRefundID(it.ID), lateData{Attempt: attempt, Intent: it.ID})
		return err
	}
	_, err = h.Sagas.Signal(ctx, attempt, func(raw json.RawMessage) (json.RawMessage, error) {
		var d payData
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

// ---- status, renewals, orphans ----

// GetPayment returns an attempt; a pending one asks the Payment Service
// (which asks PayOS) and moves its saga on, so the return page works
// without the callback (local dev).
func (h *Handler) GetPayment(ctx context.Context, p Principal, id uuid.UUID) (ports.PaymentAttempt, error) {
	a, err := h.Store.GetAttempt(ctx, id)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.PaymentAttempt{}, apperrors.ErrNotFound
	}
	if err != nil {
		return ports.PaymentAttempt{}, err
	}
	inv, err := h.Subs.GetInvoice(ctx, a.InvoiceID)
	if err != nil {
		return ports.PaymentAttempt{}, err
	}
	if _, err := h.authorize(ctx, p, Subscriber{Type: inv.SubscriberType, ID: inv.SubscriberID}, access.Manage); err != nil {
		if errors.Is(err, apperrors.ErrForbidden) {
			return ports.PaymentAttempt{}, apperrors.ErrNotFound
		}
		return ports.PaymentAttempt{}, err
	}
	if a.Status == "PENDING" && a.PaymentIntentID != nil && h.ready() == nil {
		if it, err := h.Payments.GetIntent(ctx, *a.PaymentIntentID, true); err == nil {
			if err := h.signal(ctx, a.ID, it); err != nil {
				obs.Logf(ctx, "payments: refresh %s: %v", a.ID, err) // keep the stored state
			}
		}
		return h.Store.GetAttempt(ctx, id)
	}
	return a, nil
}

// AutoCharge pays open invoices with the subscriber's default card
// (renewals). The attempt key is derived from the invoice and the attempt
// number, so concurrent workers make one attempt. Returns attempts made.
func (h *Handler) AutoCharge(ctx context.Context, limit int) (int, error) {
	if h.ready() != nil {
		return 0, nil
	}
	due, err := h.Store.DueAutoCharges(ctx, h.now(), limit)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, d := range due {
		cards, err := h.Payments.ListMethods(ctx, d.SubscriberType, d.SubscriberID)
		if err != nil {
			obs.Logf(ctx, "payments: auto-charge %s: cards: %v", d.InvoiceID, err)
			continue
		}
		var def *uuid.UUID
		for _, c := range cards {
			if c.IsDefault {
				id := c.ID
				def = &id
			}
		}
		if def == nil {
			continue
		}
		inv, err := h.Subs.GetInvoice(ctx, d.InvoiceID)
		if err != nil {
			continue
		}
		key := uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprintf("glitch:renew:%s:%d", d.InvoiceID, d.CardAttempts+1)))
		if _, err := h.pay(ctx, inv, ProviderCard, def, nil, key); err != nil &&
			!errors.Is(err, ErrDeclined) && !errors.Is(err, ErrFunds) {
			obs.Logf(ctx, "payments: auto-charge %s: %v", d.InvoiceID, err)
			continue
		}
		n++
	}
	return n, nil
}

// SweepOrphans resumes PENDING attempts whose request died before their saga
// started (older than 2 minutes): from their intent when the Payment
// Service has one, otherwise the saga starts from scratch (the intent is
// idempotent on the attempt id).
func (h *Handler) SweepOrphans(ctx context.Context, limit int) (int, error) {
	if h.ready() != nil {
		return 0, nil
	}
	orphans, err := h.Store.OrphanAttempts(ctx, h.now().Add(-2*time.Minute), limit)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, a := range orphans {
		it, err := h.Payments.FindIntent(ctx, a.ID)
		if err != nil && !errors.Is(err, ports.ErrNotFound) {
			continue // next sweep
		}
		if err := h.signal(ctx, a.ID, it); err == nil {
			n++
		}
	}
	return n, nil
}
