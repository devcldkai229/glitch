// Command worker runs the Notification background roles (D-N5):
//
//	worker --role=consumer   SQS glitch-local-notification → inbox rows (#11)
//	worker --role=janitor    retention and auto-read (#13)
//	worker --role=push       mobile push through Expo (GL-ADR-069; needs NOTIFICATION_PUSH_ENABLED=true)
//	worker --role=all        all of them (default; local development)
//
// Several consumers are safe: inserts are idempotent on
// (recipient, source event, type) and pushes follow the insert.
package main

import (
	"context"
	"errors"
	"flag"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/obsgrpc"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/adapters/inbound/sqsconsumer"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/cachedstore"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/expopush"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/grpcx"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/notification/internal/application/fanout"
	"github.com/devcldkai229/glitch/services/notification/internal/application/janitor"
	"github.com/devcldkai229/glitch/services/notification/internal/application/pushdispatch"
	"github.com/devcldkai229/glitch/services/notification/internal/config"
	communityv1 "github.com/devcldkai229/glitch/services/notification/internal/gen/community/v1"
	identityv1 "github.com/devcldkai229/glitch/services/notification/internal/gen/identity/v1"
	"github.com/devcldkai229/glitch/services/notification/internal/metrics"
	"github.com/devcldkai229/glitch/services/notification/internal/platform/cachex"
)

const sweepEvery = time.Hour

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set.
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "notification", "worker")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	role := flag.String("role", "all", "consumer | janitor | push | all")
	flag.Parse()
	if *role != "consumer" && *role != "janitor" && *role != "push" && *role != "all" {
		log.Fatalf("unknown --role=%q", *role)
	}
	obs.ServeMetrics(obsCtx, "127.0.0.1:9285")
	cfg, err := config.Load(config.DefaultPort, false)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	pool, err := pgwatch.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("db ping: %v", err)
	}
	pg := postgres.NewStore(pool)
	// Inserts bump the recipients' unread epochs (the API's cached counts).
	cache := cachex.FromEnv(ctx, "notification:")
	defer func() { _ = cache.Close() }()
	store := &cachedstore.Store{Store: pg, Cache: cache}

	var wg sync.WaitGroup
	if *role == "consumer" || *role == "all" {
		if cfg.IdentityInternalKey == "" || cfg.CommunityInternalKey == "" {
			// Every event would fail its filters and drain into the DLQ.
			log.Fatal("consumer needs IDENTITY_INTERNAL_API_KEY and COMMUNITY_INTERNAL_API_KEY")
		}
		consumer, err := sqsconsumer.New(sqsconsumer.Config{
			Endpoint: cfg.SQSEndpoint, Region: cfg.SQSRegion, QueueURL: cfg.SQSQueueURL,
			AccessKeyID: cfg.SQSAccessKeyID, SecretAccessKey: cfg.SQSSecretAccessKey,
		})
		if err != nil {
			log.Fatalf("sqs: %v", err)
		}
		identityBreaker, communityBreaker := obs.NewBreaker("notification", "identity"), obs.NewBreaker("notification", "community")
		community := &communityclient.Client{BaseURL: cfg.CommunityBaseURL, InternalKey: cfg.CommunityInternalKey,
			HTTP: obs.BreakerClient(2*time.Second, communityBreaker)}
		blocks := &identityclient.Blocks{BaseURL: cfg.IdentityBaseURL, InternalKey: cfg.IdentityInternalKey,
			HTTP: obs.BreakerClient(2*time.Second, identityBreaker)}
		if conn, err := grpcx.Dial(os.Getenv("COMMUNITY_GRPC_ADDR"), cfg.CommunityInternalKey, obsgrpc.UnaryClientBreaker(communityBreaker)); err != nil {
			log.Fatalf("grpc community: %v", err)
		} else if conn != nil {
			community.GRPC = communityv1.NewAuthzServiceClient(conn)
			log.Printf("notification-worker: community over gRPC at %s", os.Getenv("COMMUNITY_GRPC_ADDR"))
		}
		if conn, err := grpcx.Dial(os.Getenv("IDENTITY_GRPC_ADDR"), cfg.IdentityInternalKey, obsgrpc.UnaryClientBreaker(identityBreaker)); err != nil {
			log.Fatalf("grpc identity: %v", err)
		} else if conn != nil {
			blocks.GRPC = identityv1.NewUsersServiceClient(conn)
			log.Printf("notification-worker: identity over gRPC at %s", os.Getenv("IDENTITY_GRPC_ADDR"))
		}
		friends := &identityclient.Friends{BaseURL: cfg.IdentityBaseURL, InternalKey: cfg.IdentityInternalKey,
			HTTP: obs.BreakerClient(3*time.Second, identityBreaker)}
		h := &fanout.Handler{Store: store, Prefs: pg, Community: community, Blocks: blocks, Friends: friends}
		wg.Add(1)
		go func() {
			defer wg.Done()
			log.Printf("notification consumer: polling %s", cfg.SQSQueueURL)
			err := consumer.Run(ctx, func(ctx context.Context, body []byte) error {
				env, err := fanout.Decode(body)
				if err != nil {
					return err // poison: redelivered until the DLQ takes it
				}
				res, err := h.Handle(ctx, env)
				if err == nil {
					// Ids and counts only: never payloads (they carry message text).
					log.Printf("notification consumer: handled %s %s rows=%d skipped=%v", env.EventType, env.EventID, len(res.Inserted), res.Skipped)
				}
				return err
			}, 15*time.Second)
			if err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("notification consumer: %v", err)
			}
		}()
	}
	if *role == "push" || *role == "all" {
		if cfg.PushEnabled {
			wg.Add(1)
			go func() {
				defer wg.Done()
				runPush(ctx, pg, cfg)
			}()
		} else if *role == "push" {
			log.Fatal("--role=push needs NOTIFICATION_PUSH_ENABLED=true")
		} else {
			log.Printf("notification push: disabled (NOTIFICATION_PUSH_ENABLED is not true); deliveries queue")
		}
	}
	if *role == "janitor" || *role == "all" {
		j := &janitor.Janitor{Store: store}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				d, a, err := j.Sweep(ctx)
				if err != nil && ctx.Err() == nil {
					log.Printf("notification janitor: %v", err)
				} else if d+a > 0 {
					log.Printf("notification janitor: deleted=%d auto_read=%d", d, a)
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(sweepEvery):
				}
			}
		}()
	}
	log.Printf("notification worker started (role=%s)", *role)
	wg.Wait()
	log.Printf("notification worker stopped")
}

// Push loop timing: deliveries are polled often (a push should feel instant),
// receipts every minute, the queue gauge every 30 s.
const (
	pushPollEvery    = 2 * time.Second
	receiptPollEvery = time.Minute
	gaugeEvery       = 30 * time.Second
)

func runPush(ctx context.Context, store *postgres.Store, cfg config.Config) {
	sender := &expopush.Client{BaseURL: cfg.ExpoPushURL, AccessToken: cfg.ExpoAccessToken,
		HTTP: obs.BreakerClient(10*time.Second, obs.NewBreaker("notification", "expo"))}
	d := &pushdispatch.Dispatcher{Store: store, Sender: sender,
		Count: func(result string, n int) { metrics.PushSent.WithLabelValues(result).Add(float64(n)) }}
	log.Printf("notification push: dispatcher started")
	var lastReceipts, lastGauge time.Time
	for {
		// Drain while there is work, then wait.
		n, err := d.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			log.Printf("notification push: %v", err)
		}
		if time.Since(lastReceipts) >= receiptPollEvery {
			if _, err := d.CheckReceipts(ctx); err != nil && ctx.Err() == nil {
				log.Printf("notification push receipts: %v", err)
			}
			lastReceipts = time.Now()
		}
		if time.Since(lastGauge) >= gaugeEvery {
			if pending, err := store.PendingPushes(ctx); err == nil {
				metrics.PushPending.Set(float64(pending))
			}
			lastGauge = time.Now()
		}
		metrics.PushLastRun.SetToCurrentTime()
		wait := pushPollEvery
		if n == pushdispatch.ClaimLimit && err == nil {
			wait = 0
		}
		select {
		case <-ctx.Done():
			log.Printf("notification push: dispatcher stopped")
			return
		case <-time.After(wait):
		}
	}
}
