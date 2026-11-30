package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	httpapi "github.com/devcldkai229/glitch/services/commerce/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/internalapi"
	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/postgres"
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
	svc := &app.Service{
		Store:      &postgres.Store{Pool: pool},
		Users:      internalapi.NewIdentity(cfg.IdentityBaseURL, cfg.IdentityInternalKey),
		Broadcasts: internalapi.NewBroadcast(cfg.BroadcastBaseURL, cfg.BroadcastInternalKey),
		Effects:    internalapi.NewCosmetics(cfg.CosmeticsBaseURL, cfg.CosmeticsInternalKey),
	}
	// One minute: a designer's newly published gift is sendable soon after.
	go svc.RunCatalogSync(ctx, cat, time.Minute)
	return httpapi.RegisterFlares(svc)
}
