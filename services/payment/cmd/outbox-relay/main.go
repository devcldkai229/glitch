// Command outbox-relay delivers payment events to their owner services and
// expires PayOS intents past their link lifetime (GL-ADR-053).
package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/payos"
	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/postgres"
	app "github.com/devcldkai229/glitch/services/payment/internal/application/intents"
	"github.com/devcldkai229/glitch/services/payment/internal/config"
	"github.com/devcldkai229/glitch/services/payment/internal/relay"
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
	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()

	r := &relay.Relay{Pool: pool, HTTP: obs.Client(5 * time.Second), Owners: map[string]relay.Owner{
		"commerce": {URL: cfg.CommerceCallbackURL, Key: cfg.CommerceInternalKey},
	}}
	svc := &app.Service{Store: &postgres.Store{Pool: pool}}
	if cfg.PayOSOn() {
		if pc, err := payos.New(payos.Config{BaseURL: cfg.PayOSBaseURL, ClientID: cfg.PayOSClientID, APIKey: cfg.PayOSAPIKey,
			ChecksumKey: cfg.PayOSChecksumKey, HTTP: obs.Client(10 * time.Second)}); err == nil {
			svc.Links = pc
		}
	}
	deliver := time.NewTicker(250 * time.Millisecond)
	defer deliver.Stop()
	expire := time.NewTicker(30 * time.Second)
	defer expire.Stop()
	log.Printf("payment outbox-relay started")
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
		case <-expire.C:
			if n, err := svc.ExpireDue(ctx, 100); err != nil {
				log.Printf("payment expiry: %v", err)
			} else if n > 0 {
				log.Printf("payment expiry: %d intents expired", n)
			}
		}
	}
}
