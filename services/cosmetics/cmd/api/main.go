// Cosmetics API (GL-ADR-034): profile decorations — catalog, launch-gift
// claims, inventory, loadouts, decorated sets, the public loadout projection
// and the entrance / first-message effect triggers.
package main

import (
	"context"
	"errors"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/libs/go/platform/s3conn"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	httpapi "github.com/devcldkai229/glitch/services/cosmetics/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/adapters/outbound/ffmpeg"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/adapters/outbound/internalapi"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/adapters/outbound/redisx"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/adapters/outbound/s3store"
	app "github.com/devcldkai229/glitch/services/cosmetics/internal/application/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/application/designer"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/auth"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/catalog"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/config"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set, /metrics on loopback (METRICS_ADDR overrides).
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "cosmetics", "api")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	obs.ServeMetrics(obsCtx, "127.0.0.1:9091")
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pcfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	pcfg.MaxConnLifetime = 30 * time.Minute
	pool, err := pgwatch.OpenAPI(ctx, pcfg)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()
	store := &postgres.Store{Pool: pool}

	if cfg.SyncCatalog {
		cat, err := catalog.Load()
		if err != nil {
			log.Fatal(err)
		}
		n, err := store.SyncCatalog(ctx, cat)
		if err != nil {
			log.Fatalf("catalog sync: %v", err)
		}
		log.Printf("cosmetics: catalog synced (%d new revisions)", n)
	}

	var rdb *redis.Client
	if cfg.RedisURL != "" {
		opt, err := redis.ParseURL(cfg.RedisURL)
		if err != nil {
			log.Fatalf("redis url: %v", err)
		}
		rdb = redis.NewClient(opt)
		defer func() { _ = rdb.Close() }()
	} else {
		log.Printf("cosmetics: REDIS_URL unset, entrance and first-message effects are off")
	}

	svc := &app.Service{
		Store: store,
		Users: &identityclient.Resolver{BaseURL: cfg.IdentityBaseURL, InternalKey: cfg.IdentityInternalKey,
			HTTP: obs.BreakerClient(4*time.Second, obs.NewBreaker("cosmetics", "identity")), TTL: 60 * time.Second},
		Community: internalapi.NewCommunity(cfg.CommunityBaseURL, cfg.CommunityInternalKey),
		Messages:  internalapi.NewMessaging(cfg.MessagingBaseURL, cfg.MessagingInternalKey),
		Effects:   &redisx.Effects{Client: rdb},
	}
	if cfg.MediaBaseURL != "" && cfg.MediaInternalKey != "" {
		svc.Voice = internalapi.NewMedia(cfg.MediaBaseURL, cfg.MediaInternalKey)
	} else {
		log.Printf("cosmetics: MEDIA_INTERNAL_URL/KEY unset, voice-join entrances are off")
	}

	// Designer Studio (GL-ADR-035): asset bytes in S3 (LocalStack or S3_MODE=aws).
	studio := &designer.Service{Store: store, Users: svc.Users, CatalogChanged: svc.ResetCatalogCache}
	if s3conn.Enabled(cfg.S3Mode, cfg.S3Endpoint, cfg.S3Bucket) {
		objects, err := s3store.New(s3store.Config{Mode: cfg.S3Mode, Profile: cfg.S3Profile, Endpoint: cfg.S3Endpoint, Bucket: cfg.S3Bucket, Region: cfg.S3Region,
			AccessKeyID: cfg.S3AccessKeyID, SecretAccessKey: cfg.S3SecretAccessKey})
		if err != nil {
			log.Fatalf("s3: %v", err)
		}
		studio.Objects = objects
		// Transparent video gifts need ffmpeg / ffprobe (FFMPEG_BIN, FFPROBE_BIN or PATH).
		if tc := ffmpeg.New(os.Getenv("FFMPEG_BIN"), os.Getenv("FFPROBE_BIN")); tc.Available() {
			studio.Video = tc
		} else {
			log.Printf("cosmetics: ffmpeg/ffprobe not found, video gift uploads are off")
		}
	} else {
		log.Printf("cosmetics: S3_ENDPOINT unset, Designer Studio uploads are off")
	}

	verifier := &auth.JWKSVerifier{
		Issuer: cfg.Issuer, ClientID: cfg.ClientID, JWKSURL: cfg.JWKSURL, TTL: cfg.JWKSCacheTTL,
		MinRefresh: time.Minute, Client: &http.Client{Timeout: 10 * time.Second},
	}
	srv := &http.Server{
		Addr: os.Getenv("HTTP_BIND") + ":" + cfg.Port,
		Handler: obs.HTTP("cosmetics", opskit.New(opskit.FromEnv("cosmetics"), pool, "cosmetics").Wrap(
			httpapi.NewMux(httpapi.Deps{Verifier: verifier, Service: svc, Designer: studio, InternalKey: cfg.InternalKey}),
			func(mux *http.ServeMux, k *opskit.Kit) { httpapi.RegisterOps(mux, k, svc.ResetCatalogCache) })),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Printf("cosmetics listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
}
