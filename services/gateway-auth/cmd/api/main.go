package main

import (
	"context"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	httpadapter "github.com/devcldkai229/glitch/services/gateway-auth/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/gateway-auth/internal/application/fixture"
	"github.com/devcldkai229/glitch/services/gateway-auth/internal/application/verify"
	"github.com/devcldkai229/glitch/services/gateway-auth/internal/config"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set, /metrics on loopback (METRICS_ADDR overrides).
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "gateway-auth", "api")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	obs.ServeMetrics(obsCtx, "127.0.0.1:9080")
	cfg, err := config.Load(config.DefaultPort)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	var (
		verifier verify.Verifier
		fixKeys  *fixture.KeyMaterial
	)

	switch cfg.Mode {
	case config.ModeFixture:
		keys, err := fixture.Ensure(cfg.FixtureIssuer, cfg.FixtureClient)
		if err != nil {
			log.Fatalf("fixture keys: %v", err)
		}
		fixKeys = keys
		verifier = &verify.StaticVerifier{
			Issuer:    cfg.Issuer,
			ClientID:  cfg.ClientID,
			PublicKey: keys.Public,
			KeyID:     keys.KeyID,
		}
		log.Printf("gateway-auth AUTH_MODE=fixture issuer=%s client_id=%s", cfg.Issuer, cfg.ClientID)
	case config.ModeJWKS:
		verifier = &verify.JWKSVerifier{
			Issuer:     cfg.Issuer,
			ClientID:   cfg.ClientID,
			JWKSURL:    cfg.JWKSURL,
			TTL:        cfg.JWKSCacheTTL,
			MinRefresh: time.Minute,
			Client:     &http.Client{Timeout: 10 * time.Second},
		}
		log.Printf("gateway-auth AUTH_MODE=jwks issuer=%s", cfg.Issuer)
	default:
		log.Fatalf("unsupported AUTH_MODE=%q (use fixture|jwks)", cfg.Mode)
	}

	mux := httpadapter.NewMux(httpadapter.Deps{Verifier: verifier, Fixture: fixKeys})
	srv := &http.Server{
		Addr:              os.Getenv("HTTP_BIND") + ":" + cfg.Port, // HTTP_BIND=127.0.0.1 on a dev host; empty = all interfaces (containers)
		Handler:           obs.HTTP("gateway-auth", mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("gateway-auth listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
