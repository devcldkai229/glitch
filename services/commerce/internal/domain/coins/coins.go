// Package coins holds the pure rules of Coin top-ups (GL-ADR-043): the
// packages a viewer can buy, the first top-up bonus and the checks on a card
// form. Coins live on the Flares ledger (unit FLARE_CREDIT); "Coin" is the
// product name. No I/O here.
package coins

import (
	"crypto/sha256"
	"errors"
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
	StateFailed    = "FAILED"
	// StateRefunded: paid, then refunded (the order could not be, or was no
	// longer, fulfilled: GL-ADR-058).
	StateRefunded = "REFUNDED"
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
)

// CardInput is the card form as typed: passed through to the Payment
// Service, which validates and charges it (GL-ADR-053); never stored here.
type CardInput struct {
	Number, CVC, Name, Expiry string
}

// RequestHash fingerprints a top-up request: the same key with another
// package or method is a conflict, never a second order.
func RequestHash(pkg, method string) []byte {
	s := sha256.Sum256([]byte("coin.topup.v1:" + pkg + ":" + method))
	return s[:]
}
