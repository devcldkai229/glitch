// Package wiring builds the Payment use cases from configuration, the same
// way for the API and the worker (cmd/outbox-relay).
package wiring

import (
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/payos"
	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/simnet"
	app "github.com/devcldkai229/glitch/services/payment/internal/application/intents"
	"github.com/devcldkai229/glitch/services/payment/internal/config"
	"github.com/devcldkai229/glitch/services/payment/internal/metrics"
)

// Build returns the service, its store and the PayOS client (nil when off).
func Build(cfg config.Config, pool *pgxpool.Pool) (*app.Service, *postgres.Store, *payos.Client) {
	store := &postgres.Store{Pool: pool, Bus: cfg.BusOn()}
	svc := &app.Service{Store: store, Vault: store, FingerprintKey: []byte(cfg.CardFingerprintKey), Metrics: metrics.Recorder{}}
	var pc *payos.Client
	if cfg.PayOSOn() {
		var err error
		pc, err = payos.New(payos.Config{BaseURL: cfg.PayOSBaseURL, ClientID: cfg.PayOSClientID, APIKey: cfg.PayOSAPIKey,
			ChecksumKey: cfg.PayOSChecksumKey, HTTP: obs.Client(5 * time.Second), Log: store})
		if err != nil {
			log.Fatal(err)
		}
		svc.Links = pc
	} else {
		log.Printf("payment: PayOS not configured; only simulated cards are accepted")
	}
	svc.Refunds = simnet.Refunder{PayOS: pc, PayOSManual: cfg.PayOSRefundMode == "manual"}
	if pc != nil && cfg.PayOSRefundMode == "manual" {
		log.Printf("payment: PayOS refunds are manual (bank transfer + POST /internal/v1/refunds/{id}/manual-settle)")
	}
	return svc, store, pc
}
