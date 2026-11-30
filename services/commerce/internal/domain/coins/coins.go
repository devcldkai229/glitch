// Package coins holds the pure rules of Coin top-ups (GL-ADR-043): the
// packages a viewer can buy, the first top-up bonus and the checks on a card
// form. Coins live on the Flares ledger (unit FLARE_CREDIT); "Coin" is the
// product name. No I/O here.
package coins

import (
	"crypto/sha256"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Package is one top-up option. Prices are VND (integer đồng).
type Package struct {
	Code      string
	Coins     int64
	AmountVND int64
}

// VNDPerCoin is the list price of one Coin.
const VNDPerCoin = 380

// Packages are the top-up options, smallest first.
var Packages = []Package{
	{"coin-30", 30, 30 * VNDPerCoin},
	{"coin-70", 70, 70 * VNDPerCoin},
	{"coin-350", 350, 350 * VNDPerCoin},
	{"coin-700", 700, 700 * VNDPerCoin},
	{"coin-1400", 1400, 1400 * VNDPerCoin},
	{"coin-3500", 3500, 3500 * VNDPerCoin},
	{"coin-7000", 7000, 7000 * VNDPerCoin},
}

// PackageByCode finds a package.
func PackageByCode(code string) (Package, bool) {
	for _, p := range Packages {
		if p.Code == code {
			return p, true
		}
	}
	return Package{}, false
}

// Payment methods.
const (
	MethodCard  = "CARD"
	MethodPayOS = "PAYOS"
)

// Order states.
const (
	StatePending   = "PENDING"
	StatePaid      = "PAID"
	StateCancelled = "CANCELLED"
	StateExpired   = "EXPIRED"
)

// Bonus is the first top-up bonus for a package (percent of its Coins, rounded down).
func Bonus(coins int64, percent int) int64 {
	if percent <= 0 {
		return 0
	}
	return coins * int64(percent) / 100
}

// Errors of the rules.
var (
	ErrPackage = errors.New("coins: unknown package")
	ErrMethod  = errors.New("coins: unknown payment method")
	ErrCard    = errors.New("coins: card details are invalid")
	ErrExpired = errors.New("coins: the card has expired")
)

// Card is what is kept of a card: never the number or the security code.
type Card struct {
	Brand string
	Last4 string
}

// CardInput is the card form as typed.
type CardInput struct {
	Number, CVC, Name, Expiry string
}

// CheckCard validates a card form: 13–19 digits passing Luhn, a 3–4 digit
// security code, a holder name, and an expiry "MM/YY" (12/26 = December
// 2026) not before the current month.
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
	// Valid through the last day of the expiry month.
	if !time.Date(year, time.Month(month)+1, 1, 0, 0, 0, 0, time.UTC).After(now.UTC()) {
		return Card{}, ErrExpired
	}
	return Card{Brand: brand(digits), Last4: digits[len(digits)-4:]}, nil
}

// parseExpiry reads "MM/YY" (also "MM/YYYY").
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

// RequestHash fingerprints a top-up request: the same key with another
// package or method is a conflict, never a second order.
func RequestHash(pkg, method string) []byte {
	s := sha256.Sum256([]byte("coin.topup.v1:" + pkg + ":" + method))
	return s[:]
}
