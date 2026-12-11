// Package intents are the Payment Service use cases (GL-ADR-053, 058).
// Callers are owner services over the internal API; the payer never talks
// to this service except through the provider's hosted checkout, and the
// provider only through its signed webhook.
//
// Fault tolerance in one place:
//   - a provider call that may have happened but did not answer is never
//     taken as failed: the intent records it and the reconciler asks again;
//   - an owner's cancel always succeeds locally; when the provider could not
//     confirm it, the reconciler keeps asking and a payment found later is a
//     late success (the owner refunds it);
//   - refunds are records of their own, retried with backoff, idempotent on
//     (intent, key), and give up loudly (payment.refund_failed, alert).
package intents

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/payment/internal/domain/card"
	"github.com/devcldkai229/glitch/services/payment/internal/domain/payment"
	"github.com/devcldkai229/glitch/services/payment/internal/ports"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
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
	Vault ports.Vault
	// FingerprintKey keys saved cards' HMAC fingerprint (server secret).
	FingerprintKey []byte
	Links          ports.PaymentLinks // nil: PayOS off
	Refunds        ports.Refunder
	Metrics        ports.Metrics // optional
	Now            func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) noteMove(it ports.Intent, from, to, source string) {
	if s.Metrics != nil {
		s.Metrics.Transition(it.Owner, from, to, source)
	}
}

// CreateInput is an owner's request for one payment.
type CreateInput struct {
	Owner       string
	OwnerRef    string
	Payer       uuid.UUID
	AmountMinor int64
	Method      string
	Description string
	Purpose     string
	Card        payment.CardInput
	// PaymentMethodID charges a saved card of the holder (GL-ADR-059).
	PaymentMethodID *uuid.UUID
	HolderType      string
	HolderID        uuid.UUID
	ReturnURL       string
}

// Create starts (or returns, for the same owner_ref) the payment of a
// business record. A card is charged on the simulated network at once
// (SUCCEEDED, or FAILED with CARD_INVALID / CARD_EXPIRED / CARD_DECLINED /
// INSUFFICIENT_FUNDS). PayOS returns a PENDING intent with a checkout link;
// when PayOS does not answer, a PENDING intent without a link (the
// reconciler finds out whether the link exists and closes the intent).
func (s *Service) Create(ctx context.Context, in CreateInput) (ports.Intent, bool, error) {
	if !payment.Owners[in.Owner] || strings.TrimSpace(in.OwnerRef) == "" || len(in.OwnerRef) > 100 || in.Payer == uuid.Nil {
		return ports.Intent{}, false, fmt.Errorf("%w: owner, owner_ref and payer are required", ErrInvalid)
	}
	if in.AmountMinor < payment.MinAmount || in.AmountMinor > payment.MaxAmount {
		return ports.Intent{}, false, fmt.Errorf("%w: amount is %d..%d VND", ErrInvalid, payment.MinAmount, payment.MaxAmount)
	}
	if in.Purpose == "" {
		in.Purpose = "OTHER"
	}
	if !payment.Purposes[in.Purpose] {
		return ports.Intent{}, false, fmt.Errorf("%w: purpose is TOPUP, SUBSCRIPTION or OTHER", ErrInvalid)
	}
	now := s.now()
	it := ports.Intent{ID: uuid.Must(uuid.NewV7()), Owner: in.Owner, OwnerRef: in.OwnerRef, Payer: in.Payer, AmountMinor: in.AmountMinor,
		Currency: "VND", Method: in.Method, Description: clip(in.Description, 25), Purpose: in.Purpose, State: payment.StatePending}
	switch in.Method {
	case payment.MethodCard:
		if in.PaymentMethodID != nil {
			if err := s.chargeSaved(ctx, &it, in, now); err != nil {
				return ports.Intent{}, false, err
			}
			break
		}
		card, err := payment.CheckCard(in.Card, now)
		switch {
		case errors.Is(err, payment.ErrExpired):
			it.State, it.FailureCode = payment.StateFailed, "CARD_EXPIRED"
		case err != nil:
			it.State, it.FailureCode = payment.StateFailed, "CARD_INVALID"
		default:
			// Simulated card network: test cards decide (payment.DeclineCode).
			it.CardBrand, it.CardLast4 = card.Brand, card.Last4
			if code := payment.DeclineCode(card.Last4); code != "" {
				it.State, it.FailureCode = payment.StateFailed, code
			} else {
				it.State = payment.StateSucceeded
			}
		}
	case payment.MethodPayOS:
		if s.Links == nil {
			return ports.Intent{}, false, ErrPayOSOff
		}
		exp := now.Add(payment.LinkTTL)
		// A crash before the link call is resolved by the reconciler too.
		next := now.Add(payment.UnknownLinkAfter)
		it.ExpiresAt, it.NextReconcileAt = &exp, &next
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
	if created {
		s.noteMove(out, "", out.State, payment.SourceAPI)
	}
	if out.Method != payment.MethodPayOS || out.State != payment.StatePending || out.LinkState != payment.LinkNone {
		return s.withRefund(ctx, out), created, nil
	}
	// The link is created outside any transaction, then attached. The order
	// code is derived from the intent id, so a retry asks PayOS about the
	// same link (PayOS refuses a second create with code 231).
	code := orderCode(out.ID)
	url, err := s.Links.CreateLink(ctx, code, out.AmountMinor, out.Description, in.ReturnURL, in.ReturnURL, *out.ExpiresAt)
	switch {
	case err == nil:
		next := minTime(now.Add(5*time.Minute), *out.ExpiresAt)
		out, err = s.Store.AttachLink(ctx, out.ID, code, url, next, now)
		return out, created, err
	case errors.Is(err, ports.ErrUnknownOutcome):
		obs.Logf(ctx, "payment: intent %s: payos link outcome unknown: reconciling", out.ID)
		out, err = s.Store.MarkLinkUnknown(ctx, out.ID, code, now.Add(payment.UnknownLinkAfter), now)
		return out, created, err
	default:
		// PayOS refused, or the breaker is open (no call was made): failed.
		obs.Logf(ctx, "payment: intent %s: payos link: %v", out.ID, err)
		moved, ok, err := s.Store.Transition(ctx, out.ID, ports.Move{From: payment.StatePending, To: payment.StateFailed,
			Failure: "PROVIDER_UNAVAILABLE", Source: payment.SourceAPI}, now)
		if ok {
			s.noteMove(moved, payment.StatePending, payment.StateFailed, payment.SourceAPI)
		}
		return moved, created, err
	}
}

// chargeSaved charges a saved card on the simulated network: the card must
// be ACTIVE and belong to the holder the owner names; expiry and the
// card's test behaviour decide.
func (s *Service) chargeSaved(ctx context.Context, it *ports.Intent, in CreateInput, now time.Time) error {
	if s.Vault == nil {
		return fmt.Errorf("%w: no card vault", ErrInvalid)
	}
	m, err := s.Vault.GetMethod(ctx, *in.PaymentMethodID)
	if errors.Is(err, ports.ErrNotFound) || err == nil && (m.HolderType != in.HolderType || m.HolderID != in.HolderID) {
		return fmt.Errorf("%w: unknown payment method", ErrInvalid)
	}
	if err != nil {
		return err
	}
	it.PaymentMethodID, it.CardBrand, it.CardLast4 = &m.ID, m.Brand, m.Last4
	switch {
	case card.Expired(m.ExpMonth, m.ExpYear, now):
		it.State, it.FailureCode = payment.StateFailed, "CARD_EXPIRED"
	case m.ChargeBehavior == string(card.Decline):
		it.State, it.FailureCode = payment.StateFailed, "CARD_DECLINED"
	case m.ChargeBehavior == string(card.InsufficientFunds):
		it.State, it.FailureCode = payment.StateFailed, "INSUFFICIENT_FUNDS"
	default:
		it.State = payment.StateSucceeded
	}
	return nil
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

func codeOf(it ports.Intent) int64 {
	if it.ProviderRef != nil {
		return *it.ProviderRef
	}
	return orderCode(it.ID)
}

func clip(s string, n int) string {
	if r := []rune(strings.TrimSpace(s)); len(r) > n {
		return string(r[:n])
	}
	return strings.TrimSpace(s)
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func (s *Service) withRefund(ctx context.Context, it ports.Intent) ports.Intent {
	if it.State == payment.StateSucceeded || it.State == payment.StateRefunded {
		if r, err := s.Store.LiveRefund(ctx, it.ID); err == nil {
			it.Refund = r
		}
	}
	return it
}

// Get reads an intent; refresh asks the provider when it is still PENDING
// (the owner never trusts the browser's return URL). A provider that does
// not answer leaves the intent as it is (the reconciler goes on asking).
func (s *Service) Get(ctx context.Context, id uuid.UUID, refresh bool) (ports.Intent, error) {
	it, err := s.Store.Get(ctx, id)
	if errors.Is(err, ports.ErrNotFound) {
		return it, ErrNotFound
	}
	if err != nil {
		return it, err
	}
	if refresh && it.State == payment.StatePending && it.Method == payment.MethodPayOS && it.LinkState == payment.LinkCreated && s.Links != nil {
		if status, err := s.Links.LinkStatus(ctx, codeOf(it)); err == nil {
			if moved, err := s.apply(ctx, it, status, payment.SourceOwner); err == nil {
				it = moved
			}
		}
	}
	return s.withRefund(ctx, it), nil
}

// ByOwnerRef finds the intent of an owner's record (orphan sweeps).
func (s *Service) ByOwnerRef(ctx context.Context, owner, ref string) (ports.Intent, error) {
	it, err := s.Store.ByOwnerRef(ctx, owner, ref)
	if errors.Is(err, ports.ErrNotFound) {
		return it, ErrNotFound
	}
	if err != nil {
		return it, err
	}
	return s.withRefund(ctx, it), nil
}

// apply moves an intent to what the provider says (PAID, CANCELLED,
// EXPIRED); PAID also turns a locally closed intent into a late success.
func (s *Service) apply(ctx context.Context, it ports.Intent, status, source string) (ports.Intent, error) {
	now := s.now()
	var m ports.Move
	switch {
	case status == "PAID" && (it.State == payment.StatePending || it.State == payment.StateCancelled || it.State == payment.StateExpired):
		m = ports.Move{From: it.State, To: payment.StateSucceeded, Source: source, Reason: "PROVIDER_PAID"}
	case (status == "CANCELLED" || status == "EXPIRED") && it.State == payment.StatePending:
		to := payment.StateCancelled
		if status == "EXPIRED" {
			to = payment.StateExpired
		}
		m = ports.Move{From: it.State, To: to, Failure: "PROVIDER_" + status, Source: source}
	case status == "CANCELLED" || status == "EXPIRED":
		// Closed here and at the provider: confirmed.
		if it.NextReconcileAt != nil {
			return it, s.Store.Reschedule(ctx, it.ID, nil, false, now)
		}
		return it, nil
	default:
		return it, nil
	}
	out, moved, err := s.Store.Transition(ctx, it.ID, m, now)
	if err == nil && moved {
		s.noteMove(out, m.From, m.To, source)
		if payment.LateSuccess(m.From, m.To) {
			obs.Logf(ctx, "payment: intent %s (%s %s): late success: the owner refunds it", out.ID, out.Owner, out.OwnerRef)
		}
	}
	return out, err
}

// Cancel stops a PENDING intent (the owner gave up: saga compensation). It
// always succeeds locally. The provider is asked first (a payment that
// already arrived wins: SUCCEEDED is returned and the owner refunds it),
// then told to cancel the link; when it could not confirm, the intent stays
// scheduled for reconciliation and a later payment is a late success.
func (s *Service) Cancel(ctx context.Context, id uuid.UUID) (ports.Intent, error) {
	it, err := s.Get(ctx, id, false)
	if err != nil || it.State != payment.StatePending {
		return it, err
	}
	now := s.now()
	confirmed := it.Method != payment.MethodPayOS
	if it.Method == payment.MethodPayOS && s.Links != nil {
		code := codeOf(it)
		status, err := s.Links.LinkStatus(ctx, code)
		switch {
		case err == nil && status == "PAID":
			return s.apply(ctx, it, status, payment.SourceOwner)
		case errors.Is(err, ports.ErrLinkNotFound):
			confirmed = true // the link was never created
		case err == nil && status != "PENDING":
			confirmed = true // already cancelled or expired at PayOS
		case err == nil:
			confirmed = s.Links.CancelLink(ctx, code, "owner cancelled") == nil
		}
	}
	var next *time.Time
	if !confirmed {
		t := now.Add(payment.ReconcileBackoff(1))
		next = &t
	}
	out, moved, err := s.Store.Transition(ctx, id, ports.Move{From: payment.StatePending, To: payment.StateCancelled,
		Failure: "OWNER_CANCELLED", Source: payment.SourceOwner, Reconcile: next}, now)
	if err == nil && moved {
		s.noteMove(out, payment.StatePending, payment.StateCancelled, payment.SourceOwner)
	}
	return s.withRefund(ctx, out), err
}

// RefundInput asks for an intent's money back.
type RefundInput struct {
	Intent      uuid.UUID
	Key         string
	Reason      string
	RequestedBy string // "owner:<service>" or "operator:<id>"
}

// RequestRefund records a refund (idempotent on the key; one live refund
// per intent) and tries it at once; a provider that does not answer leaves
// it PENDING for the refund worker. Returns the intent with its refund.
func (s *Service) RequestRefund(ctx context.Context, in RefundInput) (ports.Intent, error) {
	if l := len(in.Key); l < 8 || l > 128 {
		return ports.Intent{}, fmt.Errorf("%w: Idempotency-Key is 8..128 characters", ErrInvalid)
	}
	if !payment.RefundReasons[in.Reason] {
		return ports.Intent{}, fmt.Errorf("%w: unknown refund reason", ErrInvalid)
	}
	if in.RequestedBy == "" || len(in.RequestedBy) > 100 {
		return ports.Intent{}, fmt.Errorf("%w: requested_by is required", ErrInvalid)
	}
	r, created, err := s.Store.RequestRefund(ctx, ports.Refund{ID: uuid.Must(uuid.NewV7()), IntentID: in.Intent, Reason: in.Reason,
		RequestedBy: in.RequestedBy, Key: in.Key}, s.now())
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return ports.Intent{}, ErrNotFound
	case errors.Is(err, ports.ErrConflict):
		return ports.Intent{}, fmt.Errorf("%w: only a succeeded payment is refunded", ErrConflict)
	case err != nil:
		return ports.Intent{}, err
	}
	if !created && r.Key != in.Key && strings.HasPrefix(in.RequestedBy, "operator:") {
		return ports.Intent{}, fmt.Errorf("%w: another refund of this payment is live", ErrConflict)
	}
	if created && s.Metrics != nil {
		s.Metrics.Refund(r.Reason, "requested")
	}
	if r.State == payment.RefundPending {
		s.processRefund(ctx, r)
	}
	return s.Get(ctx, in.Intent, false)
}

// processRefund calls the provider once for a PENDING refund.
func (s *Service) processRefund(ctx context.Context, r ports.Refund) {
	it, err := s.Store.Get(ctx, r.IntentID)
	if err != nil {
		return
	}
	now := s.now()
	if s.Refunds == nil {
		_, _ = s.Store.RefundAttemptFailed(ctx, r.ID, "NO_REFUNDER", payment.RefundMaxAttempts, now)
		return
	}
	ref, err := s.Refunds.Refund(ctx, it.Method, it.ProviderRef, r.ID, r.AmountMinor)
	if errors.Is(err, ports.ErrManualRefund) {
		// No provider refund exists: fail at once (alert PaymentRefundFailed)
		// so an operator transfers the money and calls manual-settle.
		if _, ferr := s.Store.RefundAttemptFailed(ctx, r.ID, "MANUAL_REQUIRED", 1, now); ferr == nil {
			obs.Logf(ctx, "payment: refund %s of intent %s needs a manual bank transfer", r.ID, it.ID)
			if s.Metrics != nil {
				s.Metrics.Refund(r.Reason, "failed")
			}
		}
		return
	}
	if err != nil {
		got, ferr := s.Store.RefundAttemptFailed(ctx, r.ID, "PROVIDER_UNAVAILABLE", payment.RefundMaxAttempts, now)
		if ferr == nil && s.Metrics != nil {
			outcome := "retry"
			if got.State == payment.RefundFailed {
				outcome = "failed"
				obs.Logf(ctx, "payment: refund %s of intent %s FAILED after %d attempts: operator needed", r.ID, it.ID, got.Attempts)
			}
			s.Metrics.Refund(r.Reason, outcome)
		}
		return
	}
	if _, err := s.Store.SettleRefund(ctx, r.ID, ref, now); err == nil {
		s.noteMove(it, payment.StateSucceeded, payment.StateRefunded, payment.SourceRefund)
		if s.Metrics != nil {
			s.Metrics.Refund(r.Reason, "succeeded")
		}
	}
}

// ProcessRefunds runs due refunds (worker).
func (s *Service) ProcessRefunds(ctx context.Context, limit int) (int, error) {
	due, err := s.Store.DueRefunds(ctx, s.now(), limit)
	if err != nil {
		return 0, err
	}
	for _, r := range due {
		s.processRefund(ctx, r)
	}
	return len(due), nil
}

// SettleRefundManually records the bank transfer an operator made for a
// refund the provider cannot make (GL-ADR-058, DRIFT-26). Idempotent: a
// refund already SUCCEEDED returns its intent unchanged.
func (s *Service) SettleRefundManually(ctx context.Context, id uuid.UUID, operator, bankRef string) (ports.Intent, error) {
	if operator == "" {
		return ports.Intent{}, fmt.Errorf("%w: operator is required", ErrInvalid)
	}
	if !validBankRef(bankRef) {
		return ports.Intent{}, fmt.Errorf("%w: bank_reference must be 4-64 letters, digits, '-', '_' or '.'", ErrInvalid)
	}
	it, err := s.Store.SettleRefundManually(ctx, id, operator, bankRef, s.now())
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return it, ErrNotFound
	case errors.Is(err, ports.ErrConflict):
		return it, fmt.Errorf("%w: another refund of this payment is live", ErrConflict)
	case err != nil:
		return it, err
	}
	if s.Metrics != nil {
		s.Metrics.Refund("OPERATOR", "manual_settled")
	}
	return s.withRefund(ctx, it), nil
}

func validBankRef(v string) bool {
	if len(v) < 4 || len(v) > 64 {
		return false
	}
	for _, c := range v {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

// RetryRefund is an operator putting a FAILED refund back in the queue.
func (s *Service) RetryRefund(ctx context.Context, id uuid.UUID, operator string) (ports.Refund, error) {
	if operator == "" {
		return ports.Refund{}, fmt.Errorf("%w: operator is required", ErrInvalid)
	}
	r, err := s.Store.RetryRefund(ctx, id, operator, s.now())
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return r, ErrNotFound
	case errors.Is(err, ports.ErrConflict):
		return r, fmt.Errorf("%w: the refund is not FAILED, or another refund of this payment is live", ErrConflict)
	}
	return r, err
}

// Reconcile asks the provider about due intents (worker, every 30 s):
// pending links, links whose creation timed out, and intents closed here
// while PayOS could not confirm. Returns how many it looked at.
func (s *Service) Reconcile(ctx context.Context, limit int) (int, error) {
	due, err := s.Store.DueReconcile(ctx, s.now(), limit)
	if err != nil {
		return 0, err
	}
	for _, it := range due {
		if err := s.reconcileOne(ctx, it); err != nil {
			obs.Logf(ctx, "payment: reconcile %s: %v", it.ID, err)
		}
	}
	return len(due), nil
}

func (s *Service) reconcileOne(ctx context.Context, it ports.Intent) error {
	now := s.now()
	if it.Method != payment.MethodPayOS || s.Links == nil {
		return s.Store.Reschedule(ctx, it.ID, nil, false, now)
	}
	code := codeOf(it)
	status, err := s.Links.LinkStatus(ctx, code)
	switch {
	case errors.Is(err, ports.ErrLinkNotFound):
		if it.State == payment.StatePending {
			// The create never reached PayOS: nothing can be paid.
			out, moved, err := s.Store.Transition(ctx, it.ID, ports.Move{From: payment.StatePending, To: payment.StateFailed,
				Failure: "LINK_NOT_CREATED", Source: payment.SourceReconcile}, now)
			if err == nil && moved {
				s.noteMove(out, payment.StatePending, payment.StateFailed, payment.SourceReconcile)
			}
			return err
		}
		return s.Store.Reschedule(ctx, it.ID, nil, false, now)
	case err != nil:
		return s.unreachable(ctx, it, now)
	case status == "PAID", status == "CANCELLED", status == "EXPIRED":
		_, err := s.apply(ctx, it, status, payment.SourceReconcile)
		return err
	}
	// PayOS says PENDING.
	if it.State != payment.StatePending {
		// Closed here: make PayOS agree.
		if s.Links.CancelLink(ctx, code, "closed by merchant") == nil {
			return s.Store.Reschedule(ctx, it.ID, nil, false, now)
		}
		next := now.Add(payment.ReconcileBackoff(it.ReconcileTries + 1))
		return s.Store.Reschedule(ctx, it.ID, &next, true, now)
	}
	expired := it.ExpiresAt != nil && !now.Before(*it.ExpiresAt)
	if it.LinkState != payment.LinkCreated || expired {
		// A link the payer never received (creation timed out), or one past
		// its lifetime: cancel it at PayOS and close the intent. CANCELLED and
		// EXPIRED still accept a late payment.
		to, failure := payment.StateCancelled, "LINK_UNKNOWN"
		if it.LinkState == payment.LinkCreated {
			to, failure = payment.StateExpired, "LINK_EXPIRED"
		}
		var next *time.Time
		if s.Links.CancelLink(ctx, code, failure) != nil {
			t := now.Add(payment.ReconcileBackoff(1))
			next = &t
		}
		out, moved, err := s.Store.Transition(ctx, it.ID, ports.Move{From: payment.StatePending, To: to, Failure: failure,
			Source: payment.SourceReconcile, Reconcile: next}, now)
		if err == nil && moved {
			s.noteMove(out, payment.StatePending, to, payment.SourceReconcile)
		}
		return err
	}
	next := minTime(now.Add(5*time.Minute), *it.ExpiresAt)
	return s.Store.Reschedule(ctx, it.ID, &next, false, now)
}

// unreachable handles a provider that did not answer: back off; a PENDING
// intent past expiry + grace expires locally (PSP_UNREACHABLE) and stays
// scheduled, so a payment found later is a late success; a closed intent is
// re-asked for ConfirmFor, then given up (logged).
func (s *Service) unreachable(ctx context.Context, it ports.Intent, now time.Time) error {
	tries := it.ReconcileTries + 1
	next := now.Add(payment.ReconcileBackoff(tries))
	if it.State == payment.StatePending && it.ExpiresAt != nil && now.After(it.ExpiresAt.Add(payment.UnreachableGrace)) {
		out, moved, err := s.Store.Transition(ctx, it.ID, ports.Move{From: payment.StatePending, To: payment.StateExpired,
			Failure: "PSP_UNREACHABLE", Source: payment.SourceReconcile, Reconcile: &next}, now)
		if err == nil && moved {
			s.noteMove(out, payment.StatePending, payment.StateExpired, payment.SourceReconcile)
			obs.Logf(ctx, "payment: intent %s expired while PayOS was unreachable; still reconciling", it.ID)
		}
		return err
	}
	if it.State != payment.StatePending && now.Sub(it.UpdatedAt) > payment.ConfirmFor {
		obs.Logf(ctx, "payment: intent %s: PayOS never confirmed %s within %s; giving up", it.ID, it.State, payment.ConfirmFor)
		return s.Store.Reschedule(ctx, it.ID, nil, false, now)
	}
	return s.Store.Reschedule(ctx, it.ID, &next, true, now)
}

// AcceptWebhook stores a verified provider notification once; it is
// applied by ProcessWebhooks (the provider gets its 200 at once).
func (s *Service) AcceptWebhook(ctx context.Context, e ports.ProviderEvent) (dup bool, err error) {
	if e.ID == uuid.Nil {
		e.ID = uuid.Must(uuid.NewV7())
	}
	return s.Store.SaveProviderEvent(ctx, e, s.now())
}

// ProcessWebhooks applies stored notifications: the intent is found by its
// order code, the amount must match, and the move is guarded (a repeated
// notification changes nothing).
func (s *Service) ProcessWebhooks(ctx context.Context, limit int) (int, error) {
	due, err := s.Store.DueProviderEvents(ctx, s.now(), limit)
	if err != nil {
		return 0, err
	}
	for _, e := range due {
		outcome, err := s.applyWebhook(ctx, e)
		now := s.now()
		if err != nil {
			obs.Logf(ctx, "payment: webhook %s: %v (retrying)", e.ID, err)
			_ = s.Store.RetryProviderEvent(ctx, e.ID, now)
			continue
		}
		if outcome == "AMOUNT_MISMATCH" {
			obs.Logf(ctx, "payment: webhook %s: order %d amount %d does not match the intent: not applied", e.ID, e.OrderCode, e.AmountMinor)
		}
		if s.Metrics != nil {
			s.Metrics.ProviderEvent(strings.ToLower(outcome))
		}
		if err := s.Store.FinishProviderEvent(ctx, e.ID, outcome, now); err != nil {
			obs.Logf(ctx, "payment: webhook %s: finish: %v", e.ID, err)
		}
	}
	return len(due), nil
}

func (s *Service) applyWebhook(ctx context.Context, e ports.ProviderEvent) (string, error) {
	it, err := s.Store.ByOrderCode(ctx, e.OrderCode)
	if errors.Is(err, ports.ErrNotFound) {
		return "UNKNOWN_ORDER", nil
	}
	if err != nil {
		return "", err
	}
	if !e.Paid {
		return "NOT_PAID", nil
	}
	if e.AmountMinor != it.AmountMinor {
		return "AMOUNT_MISMATCH", nil
	}
	if it.State == payment.StateSucceeded || it.State == payment.StateRefunded || it.State == payment.StateFailed {
		return "DUPLICATE", nil
	}
	if _, err := s.apply(ctx, it, "PAID", payment.SourceWebhook); err != nil {
		return "", err
	}
	return "APPLIED", nil
}
