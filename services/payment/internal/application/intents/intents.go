// Package intents are the Payment Service use cases (GL-ADR-053). Callers are
// owner services over the internal API; the payer never talks to this
// service except through the provider's hosted checkout.
package intents

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/payment/internal/domain/payment"
	"github.com/devcldkai229/glitch/services/payment/internal/ports"
)

var (
	ErrInvalid     = errors.New("intents: invalid input")
	ErrNotFound    = errors.New("intents: not found")
	ErrConflict    = errors.New("intents: conflict")
	ErrUnavailable = errors.New("intents: provider unavailable")
	ErrPayOSOff    = errors.New("intents: PayOS is not configured")
)

// Service holds the ports.
type Service struct {
	Store ports.Intents
	Links ports.PaymentLinks // nil: PayOS off
	Now   func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// CreateInput is an owner's request for one payment.
type CreateInput struct {
	Owner       string
	OwnerRef    string
	Payer       uuid.UUID
	AmountMinor int64
	Method      string
	Description string
	Card        payment.CardInput
	ReturnURL   string
}

// Create starts (or returns, for the same owner_ref) the payment of a
// business record. A card is charged on the simulated network at once
// (SUCCEEDED, or FAILED with CARD_INVALID / CARD_EXPIRED); PayOS returns a
// PENDING intent with a checkout link, settled later by Refresh.
func (s *Service) Create(ctx context.Context, in CreateInput) (ports.Intent, bool, error) {
	if !payment.Owners[in.Owner] || strings.TrimSpace(in.OwnerRef) == "" || len(in.OwnerRef) > 100 || in.Payer == uuid.Nil {
		return ports.Intent{}, false, fmt.Errorf("%w: owner, owner_ref and payer are required", ErrInvalid)
	}
	if in.AmountMinor < payment.MinAmount || in.AmountMinor > payment.MaxAmount {
		return ports.Intent{}, false, fmt.Errorf("%w: amount is %d..%d VND", ErrInvalid, payment.MinAmount, payment.MaxAmount)
	}
	now := s.now()
	it := ports.Intent{ID: uuid.Must(uuid.NewV7()), Owner: in.Owner, OwnerRef: in.OwnerRef, Payer: in.Payer, AmountMinor: in.AmountMinor,
		Currency: "VND", Method: in.Method, Description: clip(in.Description, 25), State: payment.StatePending}
	switch in.Method {
	case payment.MethodCard:
		card, err := payment.CheckCard(in.Card, now)
		switch {
		case errors.Is(err, payment.ErrExpired):
			it.State, it.FailureCode = payment.StateFailed, "CARD_EXPIRED"
		case err != nil:
			it.State, it.FailureCode = payment.StateFailed, "CARD_INVALID"
		default:
			// Simulated card network: a valid card is always charged.
			it.State, it.CardBrand, it.CardLast4 = payment.StateSucceeded, card.Brand, card.Last4
		}
	case payment.MethodPayOS:
		if s.Links == nil {
			return ports.Intent{}, false, ErrPayOSOff
		}
		exp := now.Add(payment.LinkTTL)
		it.ExpiresAt = &exp
	default:
		return ports.Intent{}, false, fmt.Errorf("%w: method is CARD or PAYOS", ErrInvalid)
	}
	out, created, err := s.Store.Create(ctx, it, now)
	if err != nil {
		return out, false, err
	}
	if !created && (out.AmountMinor != in.AmountMinor || out.Method != in.Method) {
		return out, false, fmt.Errorf("%w: owner_ref already used for another payment", ErrConflict)
	}
	if out.Method != payment.MethodPayOS || out.State != payment.StatePending || out.CheckoutURL != "" {
		return out, created, nil
	}
	// The link is created outside any transaction, then attached.
	code := orderCode(out.ID)
	url, err := s.Links.CreateLink(ctx, code, out.AmountMinor, out.Description, in.ReturnURL, in.ReturnURL, *out.ExpiresAt)
	if err != nil {
		log.Printf("payment: intent %s: payos link: %v", out.ID, err)
		return out, created, ErrUnavailable
	}
	out, err = s.Store.AttachLink(ctx, out.ID, code, url, now)
	return out, created, err
}

// orderCode derives PayOS's numeric order code from the intent id (unique,
// positive, < 2^53 so it survives JSON numbers).
func orderCode(id uuid.UUID) int64 {
	var n int64
	for _, b := range id[8:15] {
		n = n<<8 | int64(b)
	}
	return n & (1<<53 - 1)
}

func clip(s string, n int) string {
	if r := []rune(strings.TrimSpace(s)); len(r) > n {
		return string(r[:n])
	}
	return strings.TrimSpace(s)
}

// Get reads an intent; refresh asks the provider when it is still PENDING
// (the owner never trusts the browser's return URL).
func (s *Service) Get(ctx context.Context, id uuid.UUID, refresh bool) (ports.Intent, error) {
	it, err := s.Store.Get(ctx, id)
	if errors.Is(err, ports.ErrNotFound) {
		return it, ErrNotFound
	}
	if err != nil || !refresh || it.State != payment.StatePending || it.Method != payment.MethodPayOS || it.ProviderRef == nil || s.Links == nil {
		return it, err
	}
	status, err := s.Links.LinkStatus(ctx, *it.ProviderRef)
	if err != nil {
		return it, ErrUnavailable
	}
	to := map[string]string{"PAID": payment.StateSucceeded, "CANCELLED": payment.StateCancelled, "EXPIRED": payment.StateExpired}[status]
	if to == "" {
		return it, nil
	}
	it, _, err = s.Store.Move(ctx, id, payment.StatePending, to, "", s.now())
	return it, err
}

// Cancel stops a PENDING intent (the owner gave up: saga compensation).
func (s *Service) Cancel(ctx context.Context, id uuid.UUID) (ports.Intent, error) {
	it, err := s.Get(ctx, id, true)
	if err != nil || it.State != payment.StatePending {
		return it, err
	}
	it, _, err = s.Store.Move(ctx, id, payment.StatePending, payment.StateCancelled, "OWNER_CANCELLED", s.now())
	return it, err
}

// Refund returns a SUCCEEDED payment (simulated on both providers locally).
func (s *Service) Refund(ctx context.Context, id uuid.UUID) (ports.Intent, error) {
	it, err := s.Store.Get(ctx, id)
	if errors.Is(err, ports.ErrNotFound) {
		return it, ErrNotFound
	}
	if err != nil || it.State == payment.StateRefunded {
		return it, err
	}
	if it.State != payment.StateSucceeded {
		return it, fmt.Errorf("%w: only a succeeded payment is refunded", ErrConflict)
	}
	it, _, err = s.Store.Move(ctx, id, payment.StateSucceeded, payment.StateRefunded, "", s.now())
	return it, err
}

// ExpireDue settles PENDING intents past their expiry: the provider decides
// first (a late payment still counts), then the rest expire.
func (s *Service) ExpireDue(ctx context.Context, limit int) (int, error) {
	due, err := s.Store.DuePending(ctx, s.now(), limit)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, it := range due {
		got, err := s.Get(ctx, it.ID, true)
		if err != nil {
			continue
		}
		if got.State == payment.StatePending {
			if _, moved, err := s.Store.Move(ctx, it.ID, payment.StatePending, payment.StateExpired, "LINK_EXPIRED", s.now()); err == nil && moved {
				n++
			}
		}
	}
	return n, nil
}
