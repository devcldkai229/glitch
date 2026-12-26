package main

import (
	"context"
	"errors"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/obsgrpc"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	httpapi "github.com/devcldkai229/glitch/services/notification/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/cachedstore"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/grpcx"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/notification/internal/application/inbox"
	"github.com/devcldkai229/glitch/services/notification/internal/application/prefs"
	"github.com/devcldkai229/glitch/services/notification/internal/application/pushdevices"
	"github.com/devcldkai229/glitch/services/notification/internal/auth"
	"github.com/devcldkai229/glitch/services/notification/internal/config"
	communityv1 "github.com/devcldkai229/glitch/services/notification/internal/gen/community/v1"
	identityv1 "github.com/devcldkai229/glitch/services/notification/internal/gen/identity/v1"
	"github.com/devcldkai229/glitch/services/notification/internal/platform/cachex"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set, /metrics on loopback (METRICS_ADDR overrides).
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "notification", "api")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	obs.ServeMetrics(obsCtx, "127.0.0.1:9085")
	cfg, err := config.Load(config.DefaultPort, true)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	ctx := context.Background()
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	if poolCfg.MaxConns < 20 {
		poolCfg.MaxConns = 20
	}
	pool, err := pgwatch.OpenAPI(ctx, poolCfg)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("db ping: %v", err)
	}
	if cfg.IdentityInternalKey == "" || cfg.CommunityInternalKey == "" {
		log.Printf("internal keys unset: requests needing Identity/Community answer 503")
	}
	pg := postgres.NewStore(pool)
	cache := cachex.FromEnv(ctx, "notification:")
	defer func() { _ = cache.Close() }()
	if cache != nil {
		go cache.LogStats(ctx, time.Minute)
	}
	store := &cachedstore.Store{Store: pg, Cache: cache}
	identityBreaker, communityBreaker := obs.NewBreaker("notification", "identity"), obs.NewBreaker("notification", "community")
	users := &identityclient.Resolver{BaseURL: cfg.IdentityBaseURL, InternalKey: cfg.IdentityInternalKey,
		Client: obs.BreakerClient(5*time.Second, identityBreaker), TTL: 10 * time.Second}
	if conn, err := grpcx.Dial(os.Getenv("IDENTITY_GRPC_ADDR"), cfg.IdentityInternalKey, obsgrpc.UnaryClientBreaker(identityBreaker)); err != nil {
		log.Fatalf("grpc identity: %v", err)
	} else if conn != nil {
		users.GRPC = identityv1.NewUsersServiceClient(conn)
		log.Printf("notification: identity over gRPC at %s", os.Getenv("IDENTITY_GRPC_ADDR"))
	}
	community := &communityclient.Client{BaseURL: cfg.CommunityBaseURL, InternalKey: cfg.CommunityInternalKey,
		HTTP: obs.BreakerClient(5*time.Second, communityBreaker)}
	if conn, err := grpcx.Dial(os.Getenv("COMMUNITY_GRPC_ADDR"), cfg.CommunityInternalKey, obsgrpc.UnaryClientBreaker(communityBreaker)); err != nil {
		log.Fatalf("grpc community: %v", err)
	} else if conn != nil {
		community.GRPC = communityv1.NewAuthzServiceClient(conn)
		log.Printf("notification: community over gRPC at %s", os.Getenv("COMMUNITY_GRPC_ADDR"))
	}
	verifier := &auth.JWKSVerifier{Issuer: cfg.Issuer, ClientID: cfg.ClientID, JWKSURL: cfg.JWKSURL, TTL: cfg.JWKSCacheTTL,
		MinRefresh: time.Minute, Client: &http.Client{Timeout: 10 * time.Second}}

	srv := &http.Server{
		Addr: os.Getenv("HTTP_BIND") + ":" + cfg.Port, // HTTP_BIND=127.0.0.1 on a dev host; empty = all interfaces (containers)
		Handler: obs.HTTP("notification", httpapi.NewMux(httpapi.Deps{
			Verifier: verifier,
			Inbox:    &inbox.Handler{Users: users, Store: store, Community: community},
			Prefs:    &prefs.Handler{Users: users, Store: pg},
			Push:     &pushdevices.Handler{Users: users, Store: pg},
		})),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 120 * time.Second,
	}
	go func() {
		log.Printf("notification listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
