package main

import (
	"context"
	"log"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	httpapi "github.com/devcldkai229/glitch/services/publishing/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/publishing/internal/adapters/outbound/internalapi"
	"github.com/devcldkai229/glitch/services/publishing/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/publishing/internal/adapters/outbound/s3store"
	app "github.com/devcldkai229/glitch/services/publishing/internal/application/glints"
	"github.com/devcldkai229/glitch/services/publishing/internal/config"
)

// register wires the Glint routes (GL-ADR-038).
func register(_ context.Context, cfg config.Config, pool *pgxpool.Pool) func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
	communities := internalapi.NewCommunity(cfg.CommunityBaseURL, cfg.CommunityInternalKey)
	store := &postgres.Store{Pool: pool}
	svc := &app.Service{
		Store:       store,
		Collections: store,
		Users:       internalapi.NewIdentity(cfg.IdentityBaseURL, cfg.IdentityInternalKey),
		Communities: communities,
		Discovery:   communities,
	}
	if cfg.S3Endpoint != "" {
		objects, err := s3store.New(s3store.Config{Endpoint: cfg.S3Endpoint, Region: cfg.S3Region,
			QuarantineBucket: cfg.S3QuarantineBucket, AssetsBucket: cfg.S3Bucket,
			AccessKeyID: cfg.S3AccessKeyID, SecretAccessKey: cfg.S3SecretAccessKey})
		if err != nil {
			log.Fatalf("s3: %v", err)
		}
		svc.Objects = objects
	} else {
		log.Printf("publishing: S3_ENDPOINT unset, media uploads are off")
	}
	return httpapi.RegisterGlints(svc)
}
