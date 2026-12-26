// Command api is the Payment Service HTTP API (GL-ADR-053): internal routes
// for owner services to create, read, cancel and refund payment intents,
// and the public PayOS webhook (GL-ADR-058).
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
	httpapi "github.com/devcldkai229/glitch/services/payment/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/payment/internal/config"
	"github.com/devcldkai229/glitch/services/payment/internal/wiring"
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
	pool, err := pgwatch.OpenAPI(ctx, pcfg)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()

	svc, store, pc := wiring.Build(cfg, pool)
	webhookKey := ""
	if pc != nil {
		webhookKey = pc.ChecksumKey()
	}
	ops := opskit.New(opskit.FromEnv("payment"), pool, "payment")
	ops.QueueSQL = opskit.OutboxQueue("payment")
	srv := &http.Server{
		Addr: os.Getenv("HTTP_BIND") + ":" + cfg.Port,
		Handler: obs.HTTP("payment", opskit.GateRoutes(opskit.FromEnv("payment"), httpapi.NewMux(httpapi.Deps{Service: svc, Store: store, DB: pool,
			InternalKey: cfg.InternalKey, WebhookKey: webhookKey, Ops: ops}), map[string]string{"POST /internal/v1/intents": "platform.payments.enabled"})),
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
