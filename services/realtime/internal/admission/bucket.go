// Package admission bounds how fast one Realtime node accepts new WebSocket
// connections (FR-042), so a reconnect storm after a deploy or a network blip
// cannot exhaust a node's CPU, Redis or Community authz in one burst.
package admission

import (
	"math"
	"sync"
	"time"
)

// Bucket is a token bucket refilled at Rate tokens per second up to Burst.
// It is safe for concurrent use.
type Bucket struct {
	Rate  float64
	Burst float64
	Now   func() time.Time

	mu     sync.Mutex
	tokens float64
	last   time.Time
	init   bool
}

// New returns a full bucket of rate tokens per second, burst = rate.
func New(rate int) *Bucket {
	return &Bucket{Rate: float64(rate), Burst: float64(rate)}
}

func (b *Bucket) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

// Allow takes one token. When the bucket is empty it returns false and how
// long until one token is available.
func (b *Bucket) Allow() (bool, time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if !b.init {
		b.tokens, b.last, b.init = b.Burst, now, true
	}
	if el := now.Sub(b.last).Seconds(); el > 0 {
		b.tokens = math.Min(b.Burst, b.tokens+el*b.Rate)
		b.last = now
	}
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / b.Rate * float64(time.Second))
	return false, wait
}
