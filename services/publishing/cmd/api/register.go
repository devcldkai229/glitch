package main

import (
	"context"
	"log"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/libs/go/platform/s3conn"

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
	if s3conn.Enabled(cfg.S3Mode, cfg.S3Endpoint, cfg.S3Bucket) {
		objects, err := s3store.New(s3store.Config{Mode: cfg.S3Mode, Profile: cfg.S3Profile, Endpoint: cfg.S3Endpoint, Region: cfg.S3Region,
			QuarantineBucket: cfg.S3QuarantineBucket, AssetsBucket: cfg.S3Bucket,
			AccessKeyID: cfg.S3AccessKeyID, SecretAccessKey: cfg.S3SecretAccessKey})
		if err != nil {
			log.Fatalf("s3: %v", err)
		}
		svc.Objects = objects
	} else {
		log.Printf("publishing: S3_ENDPOINT unset, media uploads are off")
	}
	routes := httpapi.RegisterGlints(svc)
	return func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
		routes(mux, authMW, internalMW)
		ops := opskit.New(opskit.FromEnv("publishing"), pool, "publishing")
		ops.QueueSQL = opskit.OutboxQueue("publishing")
		ops.MountCommon(mux)
		httpapi.RegisterOps(mux, ops, store)
	}
}
