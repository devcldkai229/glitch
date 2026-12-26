// Command outbox-relay delivers Commerce outbox rows (gift.sent → live lane
// gift frames) and runs the periodic ledger reconciliation (GL-ADR-042).
package main

import (
	"context"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"github.com/devcldkai229/glitch/libs/go/platform/saga"
	"log"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/internalapi"
	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/redisboard"
	app "github.com/devcldkai229/glitch/services/commerce/internal/application/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/config"
	"github.com/devcldkai229/glitch/services/commerce/internal/relay"
	"github.com/devcldkai229/glitch/services/commerce/internal/sagas"
)

type redisPublisher struct{ c *redis.Client }

func (p redisPublisher) Publish(ctx context.Context, channel string, frame []byte) error {
	return p.c.Publish(ctx, channel, frame).Err()
}

// boardChannel carries leaderboard change hints to the live lane's board
// sockets (GL-ADR-055): no data, open pages refetch through the BFF. Sent
// after the boards are marked stale, so the refetch rebuilds them.
const boardChannel = "rt:live:board"

func boardHint(ctx context.Context, rdb *redis.Client) {
	if err := rdb.Publish(ctx, boardChannel, `{"type":"board"}`).Err(); err != nil {
		obs.Logf(ctx, "relay: leaderboard hint: %v", err)
	}
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if cfg.RedisLiveURL == "" {
		log.Fatal("config: REDIS_LIVE_URL is required for the gift relay")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	flush := obs.Setup(ctx, "commerce", "outbox-relay")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flush(c)
	}()
	obs.ServeMetrics(ctx, "127.0.0.1:9294")

	pcfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	pcfg.MaxConns = 4
	pool, err := pgwatch.Open(ctx, pcfg)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()
	opt, err := redis.ParseURL(cfg.RedisLiveURL)
	if err != nil {
		log.Fatalf("redis: %v", err)
	}
	rdb := redis.NewClient(opt)
	defer rdb.Close()

	r := &relay.Relay{Pool: pool, Publisher: redisPublisher{rdb}}
	store := &postgres.Store{Pool: pool}
	// Leaderboards (GL-ADR-047): a gift makes its windows' boards stale, and a
	// minute ticker closes finished windows (top 3 + rewards, idempotent).
	eng := &app.Engagement{Service: &app.Service{}, Store: store}
	if cfg.RedisURL != "" {
		bopt, err := redis.ParseURL(cfg.RedisURL)
		if err != nil {
			log.Fatalf("redis: %v", err)
		}
		bopt.DialTimeout, bopt.ReadTimeout, bopt.WriteTimeout = 2*time.Second, time.Second, time.Second
		boards := redis.NewClient(bopt)
		defer boards.Close()
		board := redisboard.Board{R: boards}
		r.GiftChanged = func(ctx context.Context, t time.Time) {
			if err := board.Invalidate(ctx, app.BoardKeys(t)...); err != nil {
				log.Printf("relay: invalidate leaderboards: %v", err)
			}
			boardHint(ctx, rdb)
		}
	}
	closeWindows := func() {
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if n, err := eng.CloseDue(cctx); err != nil {
			relay.WindowsClosed.WithLabelValues("error").Inc()
			log.Printf("leaderboards: close: %v", err)
		} else if n > 0 {
			relay.WindowsClosed.WithLabelValues("closed").Add(float64(n))
			boardHint(cctx, rdb) // the Hall of Fame changed
			log.Printf("leaderboards: closed %d windows", n)
		}
	}
	closeWindows()
	// Top-up sagas (GL-ADR-054): retries, payment deadlines and crash
	// recovery run here; requests and payment events advance them at once.
	// Pack purchases (GL-ADR-057) retry their grant here too.
	sagaSvc := &app.Service{Store: store}
	if cfg.PaymentBaseURL != "" && cfg.PaymentInternalKey != "" {
		sagaSvc.Payments = internalapi.NewPayment(cfg.PaymentBaseURL, cfg.PaymentInternalKey)
	}
	if cfg.CosmeticsBaseURL != "" && cfg.CosmeticsInternalKey != "" {
		sagaSvc.Packs = internalapi.NewCosmetics(cfg.CosmeticsBaseURL, cfg.CosmeticsInternalKey)
	}
	orch := sagas.New(pool, sagaSvc, "outbox-relay")
	sagaSvc.Sagas = orch
	sagaTick := time.NewTicker(2 * time.Second)
	defer sagaTick.Stop()
	closer := time.NewTicker(time.Minute)
	defer closer.Stop()
	observe := time.NewTicker(15 * time.Second)
	defer observe.Stop()
	// Gift overlays should feel instant: poll the (partial-indexed) due rows often.
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	reconcile := time.NewTicker(5 * time.Minute)
	defer reconcile.Stop()
	cleanup := time.NewTicker(time.Hour)
	defer cleanup.Stop()
	// Orphan top-ups (GL-ADR-058): orders whose request died before the saga.
	orphans := time.NewTicker(30 * time.Second)
	defer orphans.Stop()
	log.Printf("commerce outbox-relay started")
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			r.Drain(ctx)
		case <-observe.C:
			if err := r.Observe(ctx); err != nil {
				log.Printf("relay: observe: %v", err)
			}
			// Business flow gauges: paid-but-not-credited, bought-but-not-granted (GL-ADR-061).
			if orch != nil {
				if err := saga.ObserveOpen(ctx, orch, "commerce"); err != nil {
					log.Printf("sagas: observe: %v", err)
				}
			}
		case <-sagaTick.C:
			if orch != nil {
				if _, err := orch.Tick(ctx, 50); err != nil {
					log.Printf("sagas: tick: %v", err)
				}
			}
		case <-orphans.C:
			if orch != nil {
				if _, err := sagaSvc.SweepOrphanTopups(ctx, 50); err != nil {
					log.Printf("sagas: orphan top-ups: %v", err)
				}
			}
		case <-closer.C:
			closeWindows()
		case <-reconcile.C:
			rep, err := store.Reconcile(ctx)
			if err == nil {
				relay.RecordReconcile(len(rep.Mismatches), rep.Imbalance)
			}
			switch {
			case err != nil:
				log.Printf("reconcile: %v", err)
			case len(rep.Mismatches) > 0 || rep.Imbalance != 0:
				log.Printf("reconcile: MISMATCH accounts=%d mismatched=%d imbalance=%d", rep.Accounts, len(rep.Mismatches), rep.Imbalance)
			default:
				log.Printf("reconcile: ok accounts=%d", rep.Accounts)
			}
		case <-cleanup.C:
			if n, err := r.Cleanup(ctx); err != nil {
				log.Printf("cleanup: %v", err)
			} else if n > 0 {
				log.Printf("cleanup: %d delivered row(s) removed", n)
			}
		}
	}
}
