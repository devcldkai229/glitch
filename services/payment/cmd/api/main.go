// Command api is the Payment Service HTTP API (GL-ADR-053): internal routes
// for owner services to create, read, cancel and refund payment intents.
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
	httpapi "github.com/devcldkai229/glitch/services/payment/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/payos"
	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/postgres"
	app "github.com/devcldkai229/glitch/services/payment/internal/application/intents"
	"github.com/devcldkai229/glitch/services/payment/internal/config"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	flush := obs.Setup(ctx, "payment", "api")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flush(c)
	}()
	obs.ServeMetrics(ctx, "127.0.0.1:9096")

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	pcfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	pcfg.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()

	svc := &app.Service{Store: &postgres.Store{Pool: pool}}
	if cfg.PayOSOn() {
		pc, err := payos.New(payos.Config{BaseURL: cfg.PayOSBaseURL, ClientID: cfg.PayOSClientID, APIKey: cfg.PayOSAPIKey,
			ChecksumKey: cfg.PayOSChecksumKey, HTTP: obs.Client(10 * time.Second)})
		if err != nil {
			log.Fatal(err)
		}
		svc.Links = pc
	} else {
		log.Printf("payment: PayOS not configured; only simulated cards are accepted")
	}
	srv := &http.Server{
		Addr:              os.Getenv("HTTP_BIND") + ":" + cfg.Port,
		Handler:           obs.HTTP("payment", httpapi.NewMux(httpapi.Deps{Service: svc, DB: pool, InternalKey: cfg.InternalKey})),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Printf("payment listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
}
