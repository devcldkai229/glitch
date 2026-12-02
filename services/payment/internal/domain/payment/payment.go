// Package payment is the payment intent of the Payment Service (GL-ADR-053):
// one attempt to collect an amount for an owning service's business record
// (a Commerce top-up order, later a Subscription invoice), by a provider.
// Pure domain: no database, HTTP or provider code here.
package payment

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Methods (providers) of an intent.
const (
	MethodCard  = "CARD"  // simulated card network: settles at once
	MethodPayOS = "PAYOS" // PayOS payment link: settles when the payer pays
)

// States of an intent.
const (
	StatePending   = "PENDING"
	StateSucceeded = "SUCCEEDED"
	StateFailed    = "FAILED"
	StateCancelled = "CANCELLED"
	StateExpired   = "EXPIRED"
	StateRefunded  = "REFUNDED"
)

// Owners that may create intents, and the currency they charge in.
var Owners = map[string]bool{"commerce": true, "subscription": true}

// Limits.
const (
	MinAmount = 1_000       // VND
	MaxAmount = 100_000_000 // VND
	LinkTTL   = 15 * time.Minute
)

var (
	ErrCard       = errors.New("payment: card details are invalid")
	ErrExpired    = errors.New("payment: the card has expired")
	ErrInvalid    = errors.New("payment: invalid intent")
	ErrTransition = errors.New("payment: transition not allowed")
)

// next lists the allowed moves; every other move is refused (GL-ADR-058).
// A CANCELLED or EXPIRED intent moves to SUCCEEDED only when the provider
// confirms the money arrived after all ("provider truth wins"): the owner's
// order is closed by then, so the owner refunds it (late success).
var next = map[string][]string{
	StatePending:   {StateSucceeded, StateFailed, StateCancelled, StateExpired},
	StateSucceeded: {StateRefunded},
	StateCancelled: {StateSucceeded},
	StateExpired:   {StateSucceeded},
}

// LateSuccess reports a move that is a payment confirmed after the intent
// was closed locally.
func LateSuccess(from, to string) bool {
	return to == StateSucceeded && (from == StateCancelled || from == StateExpired)
}

// Sources of a state change (payment.intent_transitions.source).
const (
	SourceAPI       = "api"       // the create request itself (card charged at once)
	SourceOwner     = "owner"     // the owner asked (cancel, refresh)
	SourceWebhook   = "webhook"   // a verified provider notification
	SourceReconcile = "reconcile" // the reconciler asked the provider
	SourceOperator  = "operator"  // an operator through the internal API
	SourceRefund    = "refund"    // the refund worker
)

// Purposes of a payment (notifications, reports).
var Purposes = map[string]bool{"TOPUP": true, "SUBSCRIPTION": true, "OTHER": true}

// PayOS link states of an intent.
const (
	LinkNone    = "NONE"
	LinkCreated = "CREATED"
	LinkUnknown = "UNKNOWN" // the create call timed out: the reconciler resolves it
)

// Refunds (payment.refunds).
const (
	RefundPending   = "PENDING"
	RefundSucceeded = "SUCCEEDED"
	RefundFailed    = "FAILED"
	// RefundMaxAttempts before a refund is FAILED (operator, alert).
	RefundMaxAttempts = 12
)

// RefundReasons are the accepted reasons of a refund.
var RefundReasons = map[string]bool{"SAGA_COMPENSATION": true, "LATE_PAYMENT": true, "DUPLICATE_PAYMENT": true, "OPERATOR": true}

// Reconciliation (GL-ADR-058).
const (
	// UnreachableGrace: past expires_at by this much with the provider still
	// not answering, the intent expires locally (PSP_UNREACHABLE) and the
	// reconciler keeps asking; a payment found later is a late success.
	UnreachableGrace = 30 * time.Minute
	// UnknownLinkAfter: an intent whose link creation timed out is resolved
	// this long after it was created.
	UnknownLinkAfter = 30 * time.Second
	// ConfirmFor: how long a locally closed intent is re-asked.
	ConfirmFor = 7 * 24 * time.Hour
)

// ReconcileBackoff is the delay after the n-th failed provider call
// (30 s, 1 min, 2 min â€¦ capped at 10 min).
func ReconcileBackoff(n int) time.Duration {
	d := 30 * time.Second << min(max(n-1, 0), 5)
	return min(d, 10*time.Minute)
}

// RefundBackoff is the delay before refund attempt n+1 (5 s â€¦ 5 min).
func RefundBackoff(n int) time.Duration {
	d := 5 * time.Second << min(max(n-1, 0), 6)
	return min(d, 5*time.Minute)
}

// CanMove reports whether an intent may go from one state to another.
func CanMove(from, to string) bool {
	for _, s := range next[from] {
		if s == to {
			return true
		}
	}
	return false
}

// Final reports a state no event moves out of (REFUNDED, FAILED). CANCELLED
// and EXPIRED are not final: the provider may still confirm a payment.
func Final(s string) bool { return len(next[s]) == 0 }

// Events are the types this service writes (contracts/asyncapi/payment.yaml).
var Events = []string{"payment.succeeded", "payment.failed", "payment.cancelled", "payment.expired", "payment.refunded",
	EventRefundFailed}

// EventRefundFailed: a refund gave up (the intent stays SUCCEEDED).
const EventRefundFailed = "payment.refund_failed"

// EventType is the outbox event of reaching a state.
func EventType(state string) string { return "payment." + strings.ToLower(state) }

// Card is what is kept of a card: never the number or the security code.
type Card struct {
	Brand string
	Last4 string
}

// DeclineCode is the simulated network's answer for a valid test card:
// "" approves; …0002 is declined, …9995 has insufficient funds (the same
// test-card table the saved-card vault uses).
func DeclineCode(last4 string) string {
	switch last4 {
	case "0002":
		return "CARD_DECLINED"
	case "9995":
		return "INSUFFICIENT_FUNDS"
	}
	return ""
}

// CardInput is the card form as typed (it never leaves this service).
type CardInput struct {
	Number, CVC, Name, Expiry string
}

// CheckCard validates a card form: 13–19 digits passing Luhn, a 3–4 digit
// security code, a holder name, and an expiry "MM/YY" not before this month.
func CheckCard(in CardInput, now time.Time) (Card, error) {
	digits := strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' {
			return -1
		}
		return r
	}, in.Number)
	if len(digits) < 13 || len(digits) > 19 || !allDigits(digits) || !luhn(digits) {
		return Card{}, ErrCard
	}
	if l := len(in.CVC); l < 3 || l > 4 || !allDigits(in.CVC) {
		return Card{}, ErrCard
	}
	name := strings.TrimSpace(in.Name)
	if len([]rune(name)) < 2 || len([]rune(name)) > 80 {
		return Card{}, ErrCard
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && r != ' ' && r != '.' && r != '\'' && r != '-' {
			return Card{}, ErrCard
		}
	}
	month, year, ok := parseExpiry(in.Expiry)
	if !ok {
		return Card{}, ErrCard
	}
	if !time.Date(year, time.Month(month)+1, 1, 0, 0, 0, 0, time.UTC).After(now.UTC()) {
		return Card{}, ErrExpired
	}
	return Card{Brand: brand(digits), Last4: digits[len(digits)-4:]}, nil
}

func parseExpiry(s string) (int, int, bool) {
	m, y, ok := strings.Cut(strings.TrimSpace(s), "/")
	if !ok || len(m) != 2 || (len(y) != 2 && len(y) != 4) || !allDigits(m) || !allDigits(y) {
		return 0, 0, false
	}
	month, _ := strconv.Atoi(m)
	year, _ := strconv.Atoi(y)
	if len(y) == 2 {
		year += 2000
	}
	if month < 1 || month > 12 {
		return 0, 0, false
	}
	return month, year, true
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func luhn(d string) bool {
	sum, double := 0, false
	for i := len(d) - 1; i >= 0; i-- {
		n := int(d[i] - '0')
		if double {
			n *= 2
			if n > 9 {
				n -= 9
			}
		}
		sum += n
		double = !double
	}
	return sum%10 == 0
}

func brand(d string) string {
	switch {
	case d[0] == '4':
		return "VISA"
	case len(d) >= 2 && d[:2] >= "51" && d[:2] <= "55":
		return "MASTERCARD"
	case len(d) >= 4 && d[:4] >= "2221" && d[:4] <= "2720":
		return "MASTERCARD"
	case len(d) >= 2 && (d[:2] == "34" || d[:2] == "37"):
		return "AMEX"
	case len(d) >= 4 && d[:4] >= "3528" && d[:4] <= "3589":
		return "JCB"
	}
	return "CARD"
}
