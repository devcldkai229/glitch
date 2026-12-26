package relay

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Runner orchestrates LISTEN/NOTIFY + poll + cleanup for subscription outbox.
type Runner struct {
	Pool         *pgxpool.Pool
	Publisher    Publisher
	Claimer      *Claimer
	PollInterval time.Duration
	CleanupEvery time.Duration
	ListenChan   string
}

// Run blocks until ctx is cancelled.
func (r *Runner) Run(ctx context.Context) error {
	if r.PollInterval <= 0 {
		r.PollInterval = 500 * time.Millisecond
	}
	if r.CleanupEvery <= 0 {
		r.CleanupEvery = time.Minute
	}
	if r.ListenChan == "" {
		r.ListenChan = "subscription_outbox"
	}
	if r.Claimer == nil {
		r.Claimer = &Claimer{Pool: r.Pool}
	}

	notify := make(chan struct{}, 1)
	go r.listenLoop(ctx, notify)

	cleanupTicker := time.NewTicker(r.CleanupEvery)
	defer cleanupTicker.Stop()
	pollTicker := time.NewTicker(r.PollInterval)
	defer pollTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-notify:
			r.drain(ctx)
		case <-pollTicker.C:
			r.drain(ctx)
		case <-cleanupTicker.C:
			n, err := r.Claimer.CleanupPublished(ctx, 24*time.Hour, 5000)
			if err != nil {
				obs.Logf(ctx, "relay: cleanup: %v", err)
			} else if n > 0 {
				obs.Logf(ctx, "relay: cleanup deleted %d published events", n)
			}
		}
	}
}

func (r *Runner) drain(ctx context.Context) {
	for {
		n, err := r.Claimer.ProcessOnce(ctx, r.Publisher)
		if err != nil {
			obs.Logf(ctx, "relay: process: %v", err)
			return
		}
		if n == 0 {
			return
		}
	}
}

func (r *Runner) listenLoop(ctx context.Context, notify chan<- struct{}) {
	for {
		if ctx.Err() != nil {
			return
		}
		conn, err := r.Pool.Acquire(ctx)
		if err != nil {
			obs.Logf(ctx, "relay: listen acquire: %v", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
				continue
			}
		}
		_, err = conn.Exec(ctx, "LISTEN "+r.ListenChan)
		if err != nil {
			conn.Release()
			obs.Logf(ctx, "relay: LISTEN: %v", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
				continue
			}
		}
		for {
			notification, err := conn.Conn().WaitForNotification(ctx)
			if err != nil {
				conn.Release()
				if ctx.Err() != nil {
					return
				}
				obs.Logf(ctx, "relay: wait notify: %v", err)
				break
			}
			if notification == nil {
				continue
			}
			select {
			case notify <- struct{}{}:
			default:
			}
		}
	}
}
