package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	httpapi "github.com/devcldkai229/glitch/services/commerce/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/internalapi"
	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/payos"
	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/redisboard"
	app "github.com/devcldkai229/glitch/services/commerce/internal/application/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/catalog"
	"github.com/devcldkai229/glitch/services/commerce/internal/config"
)

// register wires the Flares routes (GL-ADR-042) and starts the catalog sync
// that pins Cosmetics gift effects.
func register(ctx context.Context, cfg config.Config, pool *pgxpool.Pool) func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
	cat, err := catalog.Load()
	if err != nil {
		log.Fatal(err)
	}
	store := &postgres.Store{Pool: pool}
	svc := &app.Service{
		Store:      store,
		Users:      internalapi.NewIdentity(cfg.IdentityBaseURL, cfg.IdentityInternalKey),
		Broadcasts: internalapi.NewBroadcast(cfg.BroadcastBaseURL, cfg.BroadcastInternalKey),
		Effects:    internalapi.NewCosmetics(cfg.CosmeticsBaseURL, cfg.CosmeticsInternalKey),
		// Coin top-ups (GL-ADR-043): PayOS when configured; cards are simulated.
		TopupReturnURL: cfg.TopupReturnURL,
	}
	if cfg.PayOSBaseURL != "" {
		pc, err := payos.New(payos.Config{BaseURL: cfg.PayOSBaseURL, ClientID: cfg.PayOSClientID, APIKey: cfg.PayOSAPIKey,
			ChecksumKey: cfg.PayOSChecksumKey})
		if err != nil {
			log.Fatal(err)
		}
		svc.Payments = pc
	} else {
		log.Printf("commerce: PayOS not configured; Coin top-ups accept simulated cards only")
	}
	// One minute: a designer's newly published gift is sendable soon after.
	go svc.RunCatalogSync(ctx, cat, time.Minute)
	flares := httpapi.RegisterFlares(svc)
	// Live goals, top supporters, leaderboards (GL-ADR-046).
	eng := &app.Engagement{Service: svc, Store: store}
	// Leaderboard read model (GL-ADR-047). Without Redis the rankings come
	// from Postgres directly (no caller rank, no rank changes).
	if cfg.RedisURL != "" {
		opt, err := redis.ParseURL(cfg.RedisURL)
		if err != nil {
			log.Fatalf("commerce: REDIS_URL: %v", err)
		}
		opt.DialTimeout, opt.ReadTimeout, opt.WriteTimeout = 2*time.Second, time.Second, time.Second
		eng.Boards = redisboard.Board{R: redis.NewClient(opt)}
	} else {
		log.Printf("commerce: REDIS_URL not set; leaderboards read Postgres directly")
	}
	engagement := httpapi.RegisterEngagement(eng)
	return func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
		flares(mux, authMW, internalMW)
		engagement(mux, authMW, internalMW)
	}
}
