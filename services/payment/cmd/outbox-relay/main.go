// Command outbox-relay is the Payment worker (GL-ADR-053, 058): it delivers
// payment events to their owners, applies stored PayOS webhooks, runs
// refunds, reconciles intents with PayOS and refreshes the alert gauges.
package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/snspub"
	"github.com/devcldkai229/glitch/services/payment/internal/config"
	"github.com/devcldkai229/glitch/services/payment/internal/metrics"
	"github.com/devcldkai229/glitch/services/payment/internal/relay"
	"github.com/devcldkai229/glitch/services/payment/internal/wiring"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	flush := obs.Setup(ctx, "payment", "outbox-relay")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flush(c)
	}()
	obs.ServeMetrics(ctx, "127.0.0.1:9296")

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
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

	r := &relay.Relay{Pool: pool, HTTP: obs.Client(5 * time.Second), Owners: map[string]relay.Owner{
		"commerce":     {URL: cfg.CommerceCallbackURL, Key: cfg.CommerceInternalKey},
		"subscription": {URL: cfg.SubscriptionCallbackURL, Key: cfg.SubscriptionInternalKey},
	}}
	if cfg.BusOn() {
		bus, err := snspub.New(snspub.Config{Endpoint: cfg.SNSEndpoint, Region: cfg.AWSRegion, TopicARN: cfg.EventsTopicARN,
			AccessKeyID: cfg.SNSAccessKeyID, SecretAccessKey: cfg.SNSSecretAccessKey})
		if err != nil {
			log.Fatalf("payment: event bus: %v", err)
		}
		r.Bus = bus
		log.Printf("payment: payment.* events also go to the event bus")
	}
	svc, store, _ := wiring.Build(cfg, pool)
	deliver := time.NewTicker(250 * time.Millisecond)
	defer deliver.Stop()
	webhooks := time.NewTicker(time.Second)
	defer webhooks.Stop()
	refunds := time.NewTicker(5 * time.Second)
	defer refunds.Stop()
	reconcile := time.NewTicker(10 * time.Second)
	defer reconcile.Stop()
	gauges := time.NewTicker(30 * time.Second)
	defer gauges.Stop()
	readGauges := func() {
		g, err := store.ReadGauges(ctx, time.Now().UTC())
		if err != nil {
			log.Printf("payment gauges: %v", err)
			return
		}
		metrics.ReconcileUnresolved.Set(float64(g.Unresolved))
		metrics.LateUnrefunded.Set(float64(g.LateUnrefunded))
		metrics.RefundsFailed.Set(float64(g.RefundsFailed))
		metrics.DeadLetters.Set(float64(g.DeadLetters))
		metrics.OutboxOldest.Set(g.OutboxOldest)
		metrics.WebhookOldest.Set(g.WebhookOldest)
	}
	readGauges()
	log.Printf("payment outbox-relay started (delivery, webhook inbox, refunds, reconciliation)")
	for {
		select {
		case <-ctx.Done():
			return
		case <-deliver.C:
			for {
				n, err := r.ProcessOnce(ctx)
				if err != nil {
					log.Printf("payment relay: %v", err)
				}
				if n == 0 || err != nil {
					break
				}
			}
		case <-webhooks.C:
			if _, err := svc.ProcessWebhooks(ctx, 50); err != nil {
				log.Printf("payment webhooks: %v", err)
			}
		case <-refunds.C:
			if _, err := svc.ProcessRefunds(ctx, 20); err != nil {
				log.Printf("payment refunds: %v", err)
			}
		case <-reconcile.C:
			if n, err := svc.Reconcile(ctx, 50); err != nil {
				log.Printf("payment reconcile: %v", err)
			} else if n > 0 {
				log.Printf("payment reconcile: %d intents checked with the provider", n)
			}
		case <-gauges.C:
			readGauges()
		}
	}
}
