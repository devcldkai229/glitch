package localauth

import (
	"context"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/prometheus/client_golang/prometheus"
)

var purged = prometheus.NewCounterVec(prometheus.CounterOpts{
	Name: "identity_auth_purged_rows_total",
	Help: "Expired refresh tokens and email codes deleted by the purge job.",
}, []string{"table"})

func init() {
	obs.Registry.MustRegister(purged)
	purged.WithLabelValues("refresh_tokens")
	purged.WithLabelValues("email_codes")
	purged.WithLabelValues("login_failures")
}

// Purger deletes expired refresh tokens, email codes and stale login-failure
// counters in small batches, so
// the tables stay proportional to live sessions instead of growing with every
// refresh. Rows are kept for Grace after expiry; a token presented after that
// is simply unknown (401), which is the same answer an expired one gets.
// Running it on several instances at once is safe: each DELETE is idempotent.
type Purger struct {
	Store *Store
	Every time.Duration // default 10 min
	Grace time.Duration // default 24 h
	Batch int           // default 5000
	Now   func() time.Time
}

func (p *Purger) defaults() {
	if p.Every <= 0 {
		p.Every = 10 * time.Minute
	}
	if p.Grace <= 0 {
		p.Grace = 24 * time.Hour
	}
	if p.Batch <= 0 {
		p.Batch = 5000
	}
	if p.Now == nil {
		p.Now = time.Now
	}
}

// Run purges once, then every Every until ctx is cancelled.
func (p *Purger) Run(ctx context.Context) {
	p.defaults()
	t := time.NewTicker(p.Every)
	defer t.Stop()
	for {
		if r, c, err := p.Once(ctx); err != nil {
			obs.Logf(ctx, "auth purge: %v", err)
		} else if r+c > 0 {
			obs.Logf(ctx, "auth purge: deleted %d refresh tokens, %d email codes", r, c)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Once deletes everything that expired more than Grace ago, batch by batch.
func (p *Purger) Once(ctx context.Context) (refresh, codes int64, err error) {
	p.defaults()
	cutoff := p.Now().Add(-p.Grace)
	if refresh, err = p.drain(ctx, "refresh_tokens", `DELETE FROM identity.auth_refresh_tokens WHERE id IN (
		SELECT id FROM identity.auth_refresh_tokens WHERE expires_at < $1 LIMIT $2)`, cutoff); err != nil {
		return refresh, 0, err
	}
	if codes, err = p.drain(ctx, "email_codes", `DELETE FROM identity.auth_email_codes WHERE id IN (
		SELECT id FROM identity.auth_email_codes WHERE expires_at < $1 LIMIT $2)`, cutoff); err != nil {
		return refresh, codes, err
	}
	// Login-failure windows last 15 min; a day-old row only keeps a stale count.
	_, err = p.drain(ctx, "login_failures", `DELETE FROM identity.auth_login_failures WHERE (account_id, source_hash) IN (
		SELECT account_id, source_hash FROM identity.auth_login_failures WHERE window_start < $1 LIMIT $2)`, cutoff)
	return refresh, codes, err
}

func (p *Purger) drain(ctx context.Context, table, sql string, cutoff time.Time) (int64, error) {
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		tag, err := p.Store.pool.Exec(ctx, sql, cutoff, p.Batch)
		if err != nil {
			return total, fmt.Errorf("purge %s: %w", table, err)
		}
		n := tag.RowsAffected()
		total += n
		purged.WithLabelValues(table).Add(float64(n))
		if n < int64(p.Batch) {
			return total, nil
		}
	}
}
