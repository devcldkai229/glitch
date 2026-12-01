// Commerce API (GL-ADR-042): Flares: gift catalog, simulated credit wallets on a double-entry ledger, idempotent gift sends and refunds.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	httpapi "github.com/devcldkai229/glitch/services/commerce/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/commerce/internal/auth"
	"github.com/devcldkai229/glitch/services/commerce/internal/config"
	"github.com/devcldkai229/glitch/services/commerce/internal/platform/obs"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	// Observability (GL-ADR-049): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT
	// is set, /metrics on loopback for the local Prometheus.
	flush := obs.Setup(ctx, "commerce", "api")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flush(c)
	}()
	obs.ServeMetrics(ctx, "127.0.0.1:9094")

	pcfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	pcfg.MaxConns = cfg.DBMaxConns
	pcfg.MaxConnLifetime = 30 * time.Minute
	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()

	verifier := &auth.JWKSVerifier{
		Issuer: cfg.Issuer, ClientID: cfg.ClientID, JWKSURL: cfg.JWKSURL, TTL: cfg.JWKSCacheTTL,
		MinRefresh: time.Minute, Client: &http.Client{Timeout: 10 * time.Second},
	}
	srv := &http.Server{
		Addr: os.Getenv("HTTP_BIND") + ":" + cfg.Port,
		Handler: obs.HTTP("commerce", httpapi.NewMux(httpapi.Deps{
			Verifier: verifier, DB: pool, InternalKey: cfg.InternalKey,
			Register: register(ctx, cfg, pool),
		})),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Printf("commerce listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
}
