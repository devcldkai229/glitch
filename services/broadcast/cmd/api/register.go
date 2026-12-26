package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	httpapi "github.com/devcldkai229/glitch/services/broadcast/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/broadcast/internal/adapters/outbound/internalapi"
	"github.com/devcldkai229/glitch/services/broadcast/internal/adapters/outbound/livebus"
	"github.com/devcldkai229/glitch/services/broadcast/internal/adapters/outbound/livekit"
	"github.com/devcldkai229/glitch/services/broadcast/internal/adapters/outbound/origin"
	"github.com/devcldkai229/glitch/services/broadcast/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/broadcast/internal/adapters/outbound/snapshot"
	app "github.com/devcldkai229/glitch/services/broadcast/internal/application/live"
	"github.com/devcldkai229/glitch/services/broadcast/internal/config"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
)

// register wires GLITCH Live (GL-ADR-040/041) and starts the ready watcher.
func register(ctx context.Context, cfg config.Config, pool *pgxpool.Pool) func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
	egress, err := livekit.New(cfg.LiveKitURL, cfg.LiveKitKey, cfg.LiveKitSecret)
	if err != nil {
		log.Fatalf("broadcast: %v", err)
	}
	if len(cfg.GrantSecret) < 32 {
		log.Fatal("broadcast: LIVE_GRANT_SECRET (≥ 32 bytes) is required: run pnpm services:env")
	}
	opt, err := redis.ParseURL(cfg.RedisLiveURL)
	if err != nil {
		log.Fatalf("broadcast: REDIS_LIVE_URL: %v", err)
	}
	svc := &app.Service{
		Store:            &postgres.Store{Pool: pool},
		Users:            internalapi.NewIdentity(cfg.IdentityBaseURL, cfg.IdentityInternalKey),
		Communities:      internalapi.NewCommunity(cfg.CommunityBaseURL, cfg.CommunityInternalKey),
		Stage:            internalapi.NewMedia(cfg.MediaBaseURL, cfg.MediaInternalKey),
		Egress:           egress,
		Origin:           origin.New(cfg.EdgeURL, ""),
		Bus:              &livebus.Bus{Client: redis.NewClient(opt)},
		GrantSecret:      []byte(cfg.GrantSecret),
		RTMPBase:         cfg.RTMPBase,
		HLSBase:          cfg.HLSBase,
		LiveWSURL:        cfg.LiveWSURL,
		WebRTCMaxViewers: cfg.WebRTCMaxViewers,
		MaxConcurrent:    cfg.MaxConcurrent,
	}
	go svc.RunWatcher(ctx, 2*time.Second)
	// Discovery thumbnails (GL-ADR-044): only when ffmpeg is there; the rest
	// of Live works without them (cards fall back to the host's art).
	if cfg.Thumbnails {
		if ff := snapshot.New(cfg.FFmpegPath, cfg.EdgeURL, ""); ff.Available() {
			svc.Snapshots = ff
			go func() {
				t := time.NewTicker(5 * time.Second)
				defer t.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-t.C:
						svc.Snap(ctx)
					}
				}
			}()
		} else {
			obs.Logf(ctx, "broadcast: ffmpeg not found (LIVE_FFMPEG_PATH): live thumbnails are off")
		}
	}
	routes := httpapi.RegisterLive(svc)
	return func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
		routes(mux, authMW, internalMW)
		ops := opskit.New(opskit.FromEnv("broadcast"), pool, "broadcast")
		ops.QueueSQL = opskit.OutboxQueue("broadcast")
		ops.MountCommon(mux)
		httpapi.RegisterOps(mux, ops, svc)
	}
}
