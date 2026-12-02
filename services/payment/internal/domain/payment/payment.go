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

// next lists the allowed moves; every other move is refused.
var next = map[string][]string{
	StatePending:   {StateSucceeded, StateFailed, StateCancelled, StateExpired},
	StateSucceeded: {StateRefunded},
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

// Final reports a state no event moves out of (REFUNDED, FAILED, …).
func Final(s string) bool { return len(next[s]) == 0 }

// Events are the types this service writes (contracts/asyncapi/payment.yaml).
var Events = []string{"payment.succeeded", "payment.failed", "payment.cancelled", "payment.expired", "payment.refunded"}

// EventType is the outbox event of reaching a state.
func EventType(state string) string { return "payment." + strings.ToLower(state) }

// Card is what is kept of a card: never the number or the security code.
type Card struct {
	Brand string
	Last4 string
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
