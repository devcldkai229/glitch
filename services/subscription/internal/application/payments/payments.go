// Package payments pays invoices (GL-ADR-028): PayOS payment links (QR /
// bank app, confirmed by a signed webhook or by polling the link) and a
// simulated card vault (cards are validated and charged locally by test-card
// rules; no card processor is involved). Every successful payment goes
// through settle.Decide on Store.PaymentEvent with event_key = attempt id,
// so an attempt is applied once however many webhooks or polls report it.
package payments

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/access"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/settle"
	"github.com/devcldkai229/glitch/services/subscription/internal/domain/card"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
)

// Providers.
const (
	ProviderPayOS = "PAYOS"
	ProviderCard  = "CARD"
)

// LinkTTL is how long a PayOS link stays payable.
const LinkTTL = 15 * time.Minute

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
)

// Handler owns payment use cases.
type Handler struct {
	Users     ports.UserResolver
	Community ports.CommunityAuthz
	Subs      ports.SubscriptionStore
	Store     ports.PaymentStore
	Links     ports.PaymentLinks // nil = PayOS disabled
	// FingerprintKey keys the card fingerprint HMAC (server secret).
	FingerprintKey []byte
	// ReturnURL / CancelURL are the web pages PayOS sends the payer back to
	// (the attempt id is appended as ?payment=…).
	ReturnURL string
	CancelURL string
	Now       func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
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

// ---- cards ----

// AddCardInput is the form (the number and CVC are used once, never stored).
type AddCardInput struct {
	Principal
	Subscriber
	Card card.Input
}

// AddCard validates and saves a card.
func (h *Handler) AddCard(ctx context.Context, in AddCardInput) (ports.PaymentMethod, error) {
	if _, err := h.authorize(ctx, in.Principal, in.Subscriber, access.Manage); err != nil {
		return ports.PaymentMethod{}, err
	}
	if len(h.FingerprintKey) < 16 {
		return ports.PaymentMethod{}, ErrNoProvider
	}
	c, err := card.Check(in.Card, h.FingerprintKey, h.now())
	switch {
	case errors.Is(err, card.ErrNumber):
		return ports.PaymentMethod{}, ErrCardNumber
	case errors.Is(err, card.ErrExpiry):
		return ports.PaymentMethod{}, ErrCardExpiry
	case errors.Is(err, card.ErrCVC):
		return ports.PaymentMethod{}, ErrCardCVC
	case errors.Is(err, card.ErrHolder):
		return ports.PaymentMethod{}, ErrCardHolder
	case err != nil:
		return ports.PaymentMethod{}, err
	}
	m, err := h.Store.AddCard(ctx, ports.PaymentMethod{
		ID: uuid.Must(uuid.NewV7()), SubscriberType: in.Type, SubscriberID: in.ID,
		Brand: string(c.Brand), Last4: c.Last4, ExpMonth: c.ExpMonth, ExpYear: c.ExpYear, Holder: c.Holder,
		Fingerprint: c.Fingerprint, ChargeBehavior: string(c.Behavior), CreatedAt: h.now(),
	})
	if errors.Is(err, ports.ErrDuplicateCard) {
		return ports.PaymentMethod{}, apperrors.ErrConflict
	}
	return m, err
}

// ListCards lists the subscriber's saved cards.
func (h *Handler) ListCards(ctx context.Context, p Principal, s Subscriber) ([]ports.PaymentMethod, error) {
	if _, err := h.authorize(ctx, p, s, access.Manage); err != nil {
		return nil, err
	}
	return h.Store.ListCards(ctx, s.Type, s.ID)
}

func (h *Handler) ownCard(ctx context.Context, p Principal, id uuid.UUID) (ports.PaymentMethod, error) {
	m, err := h.Store.GetCard(ctx, id)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.PaymentMethod{}, apperrors.ErrNotFound
	}
	if err != nil {
		return ports.PaymentMethod{}, err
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
	return h.Store.RemoveCard(ctx, id, h.now())
}

// SetDefaultCard picks the card used for renewals.
func (h *Handler) SetDefaultCard(ctx context.Context, p Principal, id uuid.UUID) error {
	if _, err := h.ownCard(ctx, p, id); err != nil {
		return err
	}
	return h.Store.SetDefaultCard(ctx, id, h.now())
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

// Checkout starts (PayOS) or performs (card) a payment.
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
	// A retried request returns the attempt it already made.
	if prev, err := h.Store.FindAttempt(ctx, inv.ID, in.IdempotencyKey); err == nil {
		return prev, outcomeErr(prev)
	} else if !errors.Is(err, ports.ErrNotFound) {
		return ports.PaymentAttempt{}, err
	}
	if inv.Status != "ISSUED" {
		return ports.PaymentAttempt{}, ErrNotPayable
	}
	if in.Provider == ProviderPayOS {
		return h.checkoutPayOS(ctx, inv, actor, in.IdempotencyKey)
	}
	if in.PaymentMethodID == nil {
		return ports.PaymentAttempt{}, apperrors.ErrInvalidInput
	}
	m, err := h.Store.GetCard(ctx, *in.PaymentMethodID)
	if err != nil || m.SubscriberType != inv.SubscriberType || m.SubscriberID != inv.SubscriberID {
		return ports.PaymentAttempt{}, apperrors.ErrNotFound
	}
	return h.chargeCard(ctx, inv, m, &actor, in.IdempotencyKey)
}

func (h *Handler) checkoutPayOS(ctx context.Context, inv ports.Invoice, actor uuid.UUID, key uuid.UUID) (ports.PaymentAttempt, error) {
	if h.Links == nil {
		return ports.PaymentAttempt{}, ErrNoProvider
	}
	if inv.Currency != "VND" {
		return ports.PaymentAttempt{}, ErrNotPayable // PayOS settles VND only
	}
	now := h.now()
	if open, err := h.Store.OpenLink(ctx, inv.ID, now); err != nil {
		return ports.PaymentAttempt{}, err
	} else if open != nil {
		return *open, nil // one live link per invoice
	}
	exp := now.Add(LinkTTL)
	a, created, err := h.Store.CreateAttempt(ctx, ports.PaymentAttempt{
		ID: uuid.Must(uuid.NewV7()), InvoiceID: inv.ID, Provider: ProviderPayOS, AmountMinor: inv.TotalMinor,
		Currency: inv.Currency, IdempotencyKey: key, ActorUserID: &actor, ExpiresAt: &exp, CreatedAt: now,
	})
	if err != nil {
		return ports.PaymentAttempt{}, err
	}
	if !created && a.CheckoutURL != "" {
		return a, nil
	}
	link, err := h.Links.CreateLink(ctx, ports.LinkRequest{
		OrderCode: a.OrderCode, Amount: a.AmountMinor, Description: description(inv),
		ReturnURL: h.ReturnURL + "?payment=" + a.ID.String(), CancelURL: h.CancelURL + "?payment=" + a.ID.String(),
		ExpiresAt: exp,
	})
	if err != nil {
		_, _ = h.Store.SettleAttempt(ctx, a.ID, "FAILED", "provider_unavailable", now)
		return ports.PaymentAttempt{}, apperrors.ErrUnavailable
	}
	if err := h.Store.SetAttemptLink(ctx, a.ID, link, now); err != nil {
		return ports.PaymentAttempt{}, err
	}
	a.CheckoutURL, a.QRCode = link.CheckoutURL, link.QRCode
	return a, nil
}

// description is PayOS's 25-character transfer note.
func description(inv ports.Invoice) string {
	d := "GLITCH " + inv.Number
	if len(d) > 25 {
		d = d[:25]
	}
	return d
}

func (h *Handler) chargeCard(ctx context.Context, inv ports.Invoice, m ports.PaymentMethod, actor *uuid.UUID, key uuid.UUID) (ports.PaymentAttempt, error) {
	now := h.now()
	a, created, err := h.Store.CreateAttempt(ctx, ports.PaymentAttempt{
		ID: uuid.Must(uuid.NewV7()), InvoiceID: inv.ID, Provider: ProviderCard, PaymentMethodID: &m.ID,
		AmountMinor: inv.TotalMinor, Currency: inv.Currency, IdempotencyKey: key, ActorUserID: actor, CreatedAt: now,
	})
	if err != nil {
		return ports.PaymentAttempt{}, err
	}
	if !created && a.Status != "PENDING" {
		return a, outcomeErr(a)
	}
	// The simulated network: expiry, then the card's test behaviour.
	status, code := "SUCCEEDED", ""
	switch {
	case card.Expired(m.ExpMonth, m.ExpYear, now):
		status, code = "FAILED", "expired_card"
	case m.ChargeBehavior == string(card.Decline):
		status, code = "FAILED", "card_declined"
	case m.ChargeBehavior == string(card.InsufficientFunds):
		status, code = "FAILED", "insufficient_funds"
	}
	if err := h.apply(ctx, a, status, code); err != nil {
		return ports.PaymentAttempt{}, err
	}
	a, err = h.Store.GetAttempt(ctx, a.ID)
	if err != nil {
		return ports.PaymentAttempt{}, err
	}
	return a, outcomeErr(a)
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

// apply records the outcome on the invoice/subscription (once, keyed by the
// attempt id) and settles the attempt.
func (h *Handler) apply(ctx context.Context, a ports.PaymentAttempt, status, code string) error {
	now := h.now()
	outcome := settle.Succeeded
	if status != "SUCCEEDED" {
		outcome = settle.Failed
	}
	_, _, _, err := h.Subs.PaymentEvent(ctx, a.InvoiceID, a.ID, outcome, now, settle.Decide(outcome, now))
	if err != nil && !errors.Is(err, ports.ErrNotFound) {
		return fmt.Errorf("payments: apply %s: %w", a.ID, err)
	}
	_, err = h.Store.SettleAttempt(ctx, a.ID, status, code, now)
	return err
}

// ---- status, webhook, renewals ----

// GetPayment returns an attempt; a pending PayOS attempt is refreshed from
// PayOS, so the return page works without a reachable webhook (local dev).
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
	if a.Status == "PENDING" && a.Provider == ProviderPayOS && h.Links != nil {
		if err := h.refresh(ctx, a); err != nil {
			log.Printf("payments: refresh %s: %v", a.ID, err) // keep the stored state
		}
		return h.Store.GetAttempt(ctx, id)
	}
	return a, nil
}

func (h *Handler) refresh(ctx context.Context, a ports.PaymentAttempt) error {
	st, err := h.Links.GetLink(ctx, a.OrderCode)
	if err != nil {
		return err
	}
	switch st {
	case "PAID":
		return h.apply(ctx, a, "SUCCEEDED", "")
	case "CANCELLED":
		_, err = h.Store.SettleAttempt(ctx, a.ID, "CANCELLED", "cancelled_by_payer", h.now())
	case "EXPIRED":
		_, err = h.Store.SettleAttempt(ctx, a.ID, "EXPIRED", "link_expired", h.now())
	}
	return err
}

// Webhook verifies and applies a PayOS notification (idempotent). The amount
// must match the attempt; anything else is ignored.
func (h *Handler) Webhook(ctx context.Context, body []byte) error {
	if h.Links == nil {
		return ErrNoProvider
	}
	ev, err := h.Links.VerifyWebhook(body)
	if err != nil {
		return apperrors.ErrForbidden
	}
	a, err := h.Store.GetAttemptByOrderCode(ctx, ev.OrderCode)
	if errors.Is(err, ports.ErrNotFound) {
		return nil // e.g. PayOS's "confirm webhook" test call
	}
	if err != nil {
		return err
	}
	if a.Status != "PENDING" || !ev.Paid {
		return nil
	}
	if ev.Amount != a.AmountMinor {
		log.Printf("payments: webhook amount mismatch for attempt %s", a.ID)
		return nil
	}
	return h.apply(ctx, a, "SUCCEEDED", "")
}

// AutoCharge pays open invoices with the subscriber's default card
// (renewals). Returns the number of attempts made.
func (h *Handler) AutoCharge(ctx context.Context, limit int) (int, error) {
	due, err := h.Store.DueAutoCharges(ctx, h.now(), limit)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, d := range due {
		inv, err := h.Subs.GetInvoice(ctx, d.InvoiceID)
		if err != nil {
			continue
		}
		m, err := h.Store.GetCard(ctx, d.PaymentMethodID)
		if err != nil {
			continue
		}
		if _, err := h.chargeCard(ctx, inv, m, nil, uuid.Must(uuid.NewV7())); err != nil &&
			!errors.Is(err, ErrDeclined) && !errors.Is(err, ErrFunds) {
			log.Printf("payments: auto-charge %s: %v", d.InvoiceID, err)
			continue
		}
		n++
	}
	return n, nil
}
