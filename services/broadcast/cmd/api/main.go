// Broadcast Control API (GL-ADR-040): GLITCH Live control plane: broadcast state machine, encoder jobs, playback grants, stage roles and moderation.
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

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	httpapi "github.com/devcldkai229/glitch/services/broadcast/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/broadcast/internal/auth"
	"github.com/devcldkai229/glitch/services/broadcast/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	// Observability (GL-ADR-049): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT
	// is set, /metrics on loopback (METRICS_ADDR overrides, e.g. a second replica).
	flush := obs.Setup(ctx, "broadcast", "api")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flush(c)
	}()
	obs.ServeMetrics(ctx, "127.0.0.1:9093")

	pcfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	pcfg.MaxConns = cfg.DBMaxConns
	pcfg.MaxConnLifetime = 30 * time.Minute
	pool, err := pgwatch.OpenAPI(ctx, pcfg)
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
		Handler: obs.HTTP("broadcast", opskit.GateRoutes(opskit.FromEnv("broadcast"), httpapi.NewMux(httpapi.Deps{
			Verifier: verifier, DB: pool, InternalKey: cfg.InternalKey,
			Register: register(ctx, cfg, pool),
		}), map[string]string{"POST /v1/broadcasts/{id}/start": "platform.live.enabled"})),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Printf("broadcast listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
}
