// Media Control API (GL-ADR-032): community voice admission in front of a
// self-hosted LiveKit SFU, plus the reconciler loop.
package main

import (
	"context"
	"errors"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	httpapi "github.com/devcldkai229/glitch/services/media/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/media/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/media/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/media/internal/adapters/outbound/livekit"
	"github.com/devcldkai229/glitch/services/media/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/media/internal/adapters/outbound/redisx"
	"github.com/devcldkai229/glitch/services/media/internal/application/voice"
	"github.com/devcldkai229/glitch/services/media/internal/auth"
	"github.com/devcldkai229/glitch/services/media/internal/config"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set, /metrics on loopback (METRICS_ADDR overrides).
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "media", "api")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	obs.ServeMetrics(obsCtx, "127.0.0.1:9087")
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()

	lk, err := livekit.New(cfg.LiveKitAPIURL, cfg.LiveKitAPIKey, cfg.LiveKitAPISecret)
	if err != nil {
		log.Fatal(err)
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
		log.Printf("media: REDIS_URL unset, roster deltas are not pushed (clients see snapshots only)")
	}

	svc := &voice.Service{
		MaxCamera: cfg.MaxCamera, MaxScreen: cfg.MaxScreen,
		Users: &identityclient.Resolver{BaseURL: cfg.IdentityBaseURL, InternalKey: cfg.IdentityInternalKey,
			HTTP: obs.BreakerClient(4*time.Second, obs.NewBreaker("media", "identity")), TTL: 60 * time.Second},
		Authz: &communityclient.Client{BaseURL: cfg.CommunityBaseURL, InternalKey: cfg.CommunityInternalKey,
			HTTP: obs.BreakerClient(4*time.Second, obs.NewBreaker("media", "community")), TTL: 5 * time.Second},
		Store:     &postgres.Store{Pool: pool},
		Rooms:     lk,
		Tokens:    lk,
		Publisher: &redisx.Publisher{Client: rdb},
		PublicURL: cfg.LiveKitPublicURL,
		// AI capture workers (GL-ADR-062) signal on loopback: ws(s) of the admin URL.
		InternalURL: strings.Replace(cfg.LiveKitAPIURL, "http", "ws", 1),
	}
	go svc.RunReconciler(ctx, cfg.ReconcileEvery)

	verifier := &auth.JWKSVerifier{
		Issuer: cfg.Issuer, ClientID: cfg.ClientID, JWKSURL: cfg.JWKSURL, TTL: cfg.JWKSCacheTTL,
		MinRefresh: time.Minute, Client: &http.Client{Timeout: 10 * time.Second},
	}
	srv := &http.Server{
		Addr: os.Getenv("HTTP_BIND") + ":" + cfg.Port,
		Handler: obs.HTTP("media", opskit.New(opskit.FromEnv("media"), pool, "media").Wrap(
			httpapi.NewMux(httpapi.Deps{Verifier: verifier, Voice: svc, Webhooks: lk, InternalKey: cfg.InternalKey}),
			func(mux *http.ServeMux, k *opskit.Kit) { httpapi.RegisterOps(mux, k, svc) })),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Printf("media listening on %s (livekit %s)", srv.Addr, lk)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
}
