// Package flares holds the pure rules of the Flares gift simulator
// (GL-ADR-042): simulated credits only — no purchase, no payout, no
// withdrawal, no conversion to money. No I/O here.
package flares

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Unit is the only ledger unit.
const Unit = "FLARE_CREDIT"

// Platform accounts seeded by migration 00001 (fixed ids). Their balance is
// the sum of their entries: the cache is not maintained, so a gift never
// row-locks a platform-wide hot row.
var (
	GrantSource = uuid.MustParse("01a2f000-0000-7000-8000-000000000001")
	GiftSink    = uuid.MustParse("01a2f000-0000-7000-8000-000000000002")
)

// Simulator limits.
const (
	// DailyGrant is the free daily top-up.
	DailyGrant int64 = 100
	// BalanceCap stops the daily grant from piling up credits.
	BalanceCap int64 = 1000
	// MaxQuantity bounds one send (matches chk_gift_sends_quantity).
	MaxQuantity = 99
)

// Errors of the rules.
var (
	ErrQuantity     = errors.New("flares: quantity must be 1..99")
	ErrKey          = errors.New("flares: Idempotency-Key must be 8..128 visible characters")
	ErrInsufficient = errors.New("flares: not enough credits")
	ErrSelfGift     = errors.New("flares: you cannot send a gift to yourself")
)

// GrantAmount is what today's grant adds to a balance (0 at or above the cap).
func GrantAmount(balance int64) int64 {
	if balance >= BalanceCap {
		return 0
	}
	return min(DailyGrant, BalanceCap-balance)
}

// DailyKey is the idempotency key of a user's grant for the UTC day of now:
// UNIQUE (actor_id, idempotency_key) makes it once per day.
func DailyKey(now time.Time) string { return "daily:" + now.UTC().Format("2006-01-02") }

// NextGrant is the start of the next UTC day.
func NextGrant(now time.Time) time.Time {
	y, m, d := now.UTC().Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)
}

// CheckKey validates a client idempotency key.
func CheckKey(k string) error {
	if len(k) < 8 || len(k) > 128 || strings.HasPrefix(k, "daily:") || strings.HasPrefix(k, "refund:") {
		return ErrKey
	}
	for _, r := range k {
		if r <= ' ' || r > '~' {
			return ErrKey
		}
	}
	return nil
}

// CheckQuantity validates a send quantity.
func CheckQuantity(q int) error {
	if q < 1 || q > MaxQuantity {
		return ErrQuantity
	}
	return nil
}

// SendHash fingerprints a send request: the same key with a different
// request is a conflict, never a second charge. A free (voucher) send is a
// different request from a paid one.
func SendHash(broadcast, gift uuid.UUID, quantity int, voucher bool) []byte {
	h := sha256.New()
	h.Write([]byte("gift.send.v1"))
	h.Write(broadcast[:])
	h.Write(gift[:])
	var q [4]byte
	binary.BigEndian.PutUint32(q[:], uint32(quantity))
	h.Write(q[:])
	if voucher {
		h.Write([]byte("voucher"))
	}
	return h.Sum(nil)
}

// GrantHash fingerprints a daily grant.
func GrantHash(key string) []byte {
	s := sha256.Sum256([]byte("daily.grant.v1:" + key))
	return s[:]
}

// RefundHash fingerprints the refund of one send.
func RefundHash(send uuid.UUID) []byte {
	s := sha256.Sum256(append([]byte("gift.refund.v1:"), send[:]...))
	return s[:]
}
