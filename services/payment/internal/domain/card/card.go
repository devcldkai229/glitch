// Package card validates saved cards for the Payment Service's simulated
// vault (GL-ADR-059; moved from Subscription, GL-ADR-028). There is no card
// processor: a card is checked locally (Luhn, expiry, CVC shape), reduced to
// what a receipt shows (brand, last4, expiry) plus a keyed fingerprint, and
// its charge outcome follows test-card rules. The full number and the CVC
// never leave this package's caller.
package card

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"strings"
	"time"
	"unicode"
)

// Errors (each maps to a field the form can highlight).
var (
	ErrNumber = errors.New("card: invalid number")
	ErrExpiry = errors.New("card: expired or invalid expiry")
	ErrCVC    = errors.New("card: invalid security code")
	ErrHolder = errors.New("card: invalid holder name")
)

// Brand is the card network.
type Brand string

const (
	BrandVisa       Brand = "VISA"
	BrandMastercard Brand = "MASTERCARD"
	BrandAmex       Brand = "AMEX"
	BrandJCB        Brand = "JCB"
	BrandNapas      Brand = "NAPAS"
	BrandUnknown    Brand = "UNKNOWN"
)

// Behavior is the simulated charge outcome of a card.
type Behavior string

const (
	Approve           Behavior = "APPROVE"
	Decline           Behavior = "DECLINE"
	InsufficientFunds Behavior = "INSUFFICIENT_FUNDS"
)

// Input is what the form sends.
type Input struct {
	Number   string
	ExpMonth int
	ExpYear  int // 2 or 4 digits
	CVC      string
	Holder   string
}

// Checked is the only thing kept about a card.
type Checked struct {
	Brand       Brand
	Last4       string
	ExpMonth    int
	ExpYear     int
	Holder      string
	Fingerprint []byte // HMAC-SHA256(key, digits)
	Behavior    Behavior
}

// Digits strips spaces and dashes; anything else is invalid.
func Digits(raw string) (string, bool) {
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-':
		default:
			return "", false
		}
	}
	return b.String(), true
}

// Luhn reports whether digits pass the mod-10 check.
func Luhn(digits string) bool {
	sum, double := 0, false
	for i := len(digits) - 1; i >= 0; i-- {
		d := int(digits[i] - '0')
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return len(digits) > 0 && sum%10 == 0
}

// BrandOf detects the network from the leading digits.
func BrandOf(d string) Brand {
	p := func(n int) int {
		v := 0
		for i := 0; i < n && i < len(d); i++ {
			v = v*10 + int(d[i]-'0')
		}
		return v
	}
	switch {
	case strings.HasPrefix(d, "4"):
		return BrandVisa
	case p(2) >= 51 && p(2) <= 55, p(4) >= 2221 && p(4) <= 2720:
		return BrandMastercard
	case p(2) == 34 || p(2) == 37:
		return BrandAmex
	case p(4) >= 3528 && p(4) <= 3589:
		return BrandJCB
	case strings.HasPrefix(d, "9704"):
		return BrandNapas
	}
	return BrandUnknown
}

// behaviorOf maps test cards to outcomes (like common test-card tables):
// …0002 is declined, …9995 has insufficient funds, anything else approves.
func behaviorOf(d string) Behavior {
	switch {
	case strings.HasSuffix(d, "0002"):
		return Decline
	case strings.HasSuffix(d, "9995"):
		return InsufficientFunds
	}
	return Approve
}

// Check validates in and returns what may be stored.
func Check(in Input, fingerprintKey []byte, now time.Time) (Checked, error) {
	d, ok := Digits(in.Number)
	if !ok || len(d) < 12 || len(d) > 19 || !Luhn(d) {
		return Checked{}, ErrNumber
	}
	brand := BrandOf(d)
	year := in.ExpYear
	if year >= 0 && year < 100 {
		year += 2000
	}
	if in.ExpMonth < 1 || in.ExpMonth > 12 || year < 2000 || year > 2100 {
		return Checked{}, ErrExpiry
	}
	// Valid through the last day of the expiry month.
	if !now.Before(time.Date(year, time.Month(in.ExpMonth)+1, 1, 0, 0, 0, 0, time.UTC)) {
		return Checked{}, ErrExpiry
	}
	cvc := strings.TrimSpace(in.CVC)
	want := 3
	if brand == BrandAmex {
		want = 4
	}
	if len(cvc) != want || strings.IndexFunc(cvc, func(r rune) bool { return !unicode.IsDigit(r) }) >= 0 {
		return Checked{}, ErrCVC
	}
	holder := strings.Join(strings.Fields(in.Holder), " ")
	if holder == "" || len([]rune(holder)) > 100 {
		return Checked{}, ErrHolder
	}
	mac := hmac.New(sha256.New, fingerprintKey)
	mac.Write([]byte(d))
	return Checked{
		Brand: brand, Last4: d[len(d)-4:], ExpMonth: in.ExpMonth, ExpYear: year,
		Holder: strings.ToUpper(holder), Fingerprint: mac.Sum(nil), Behavior: behaviorOf(d),
	}, nil
}

// Expired reports whether a stored card can no longer be charged.
func Expired(month, year int, now time.Time) bool {
	return !now.Before(time.Date(year, time.Month(month)+1, 1, 0, 0, 0, 0, time.UTC))
}
