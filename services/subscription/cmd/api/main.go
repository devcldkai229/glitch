package main

import (
	"context"
	"errors"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/obsgrpc"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	httpapi "github.com/devcldkai229/glitch/services/subscription/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/cachedstore"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/grpcx"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/paymentclient"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/billing"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/entitlements"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/manage"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/override"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/payments"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/paymentsim"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/quota"
	"github.com/devcldkai229/glitch/services/subscription/internal/auth"
	"github.com/devcldkai229/glitch/services/subscription/internal/config"
	communityv1 "github.com/devcldkai229/glitch/services/subscription/internal/gen/community/v1"
	identityv1 "github.com/devcldkai229/glitch/services/subscription/internal/gen/identity/v1"
	"github.com/devcldkai229/glitch/services/subscription/internal/platform/cachex"
	"github.com/devcldkai229/glitch/services/subscription/internal/sagas"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set, /metrics on loopback (METRICS_ADDR overrides).
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "subscription", "api")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	obs.ServeMetrics(obsCtx, "127.0.0.1:9086")
	cfg, err := config.Load(config.DefaultPort)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	ctx := context.Background()
	db, err := postgres.Open(ctx, postgres.OpenConfig{DatabaseURL: cfg.DatabaseURL, MaxConns: 10, API: true})
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()

	store := postgres.NewStore(db.Pool)
	identityBreaker, communityBreaker := obs.NewBreaker("subscription", "identity"), obs.NewBreaker("subscription", "community")
	users := &identityclient.Resolver{
		BaseURL: cfg.IdentityBaseURL, InternalKey: cfg.IdentityInternalKey,
		Client: obs.BreakerClient(5*time.Second, identityBreaker), TTL: 10 * time.Second, // short: a suspended account must stop paying/using quickly
	}
	if conn, err := grpcx.Dial(os.Getenv("IDENTITY_GRPC_ADDR"), cfg.IdentityInternalKey, obsgrpc.UnaryClientBreaker(identityBreaker)); err != nil {
		log.Fatalf("grpc identity: %v", err)
	} else if conn != nil {
		users.GRPC = identityv1.NewUsersServiceClient(conn)
		log.Printf("subscription: identity over gRPC at %s", os.Getenv("IDENTITY_GRPC_ADDR"))
	}
	community := &communityclient.Client{
		BaseURL: cfg.CommunityBaseURL, InternalKey: cfg.CommunityInternalKey, HTTP: obs.BreakerClient(5*time.Second, communityBreaker),
	}
	if conn, err := grpcx.Dial(os.Getenv("COMMUNITY_GRPC_ADDR"), cfg.CommunityInternalKey, obsgrpc.UnaryClientBreaker(communityBreaker)); err != nil {
		log.Fatalf("grpc community: %v", err)
	} else if conn != nil {
		community.GRPC = communityv1.NewAuthzServiceClient(conn)
		log.Printf("subscription: community over gRPC at %s", os.Getenv("COMMUNITY_GRPC_ADDR"))
	}
	// Cache tier: catalogue and #13 snapshots (epoch-invalidated by the relay).
	// Quota reserve/commit (metered, paid) resolves against PostgreSQL directly.
	cache := cachex.FromEnv(ctx, "subscription:")
	defer func() { _ = cache.Close() }()
	if cache != nil {
		go cache.LogStats(ctx, time.Minute)
	}
	catalog := &cachedstore.Catalog{SubscriptionStore: store, Cache: cache}
	resolver := &entitlements.Resolver{Store: &cachedstore.Entitlements{EntitlementStore: store, Cache: cache}, Catalog: store}
	strictResolver := &entitlements.Resolver{Store: store, Catalog: store}
	verifier := &auth.JWKSVerifier{
		Issuer: cfg.Issuer, ClientID: cfg.ClientID, JWKSURL: cfg.JWKSURL, TTL: cfg.JWKSCacheTTL,
		MinRefresh: time.Minute, Client: &http.Client{Timeout: 10 * time.Second},
	}
	for name, key := range map[string]string{
		"SUBSCRIPTION_INTERNAL_API_KEY (#13 entitlements)": cfg.EntitlementsKey,
		"SUBSCRIPTION_QUOTA_KEY (#14-#16 quota)":           cfg.QuotaKey,
	} {
		if key == "" {
			log.Printf("internal: %s unset, those routes answer 503", name)
		}
	}
	if cfg.SimulatorEnabled {
		log.Printf("payment simulator: ENABLED (#12) — simulated billing only, no real payments")
	}

	// Invoices are paid through the Payment Service (GL-ADR-059); the saga
	// runs in the request up to its first wait, the worker ticks the rest.
	pay := &payments.Handler{Users: users, Community: community, Subs: store, Store: store, ReturnURL: cfg.PaymentReturnURL}
	if pc := paymentclient.New(cfg.PaymentBaseURL, cfg.PaymentInternalKey); pc != nil {
		pay.Payments = pc
		sagas.New(store.Pool(), pay, "api")
		log.Printf("payments: Payment Service at %s", cfg.PaymentBaseURL)
	} else {
		log.Printf("payments: PAYMENT_INTERNAL_URL / PAYMENT_INTERNAL_API_KEY unset; checkout disabled")
	}
	mux := httpapi.NewMux(httpapi.Deps{
		Pay:              pay,
		Verifier:         verifier,
		Billing:          &billing.Handler{Users: users, Community: community, Store: catalog, Usage: store, Resolver: resolver},
		Manage:           &manage.Handler{Users: users, Community: community, Store: store},
		Payments:         &paymentsim.Handler{Enabled: cfg.SimulatorEnabled, Users: users, Community: community, Store: store},
		Entitlements:     resolver,
		Quota:            &quota.Handler{Usage: store, Resolver: strictResolver},
		EntitlementsKey:  cfg.EntitlementsKey,
		QuotaKey:         cfg.QuotaKey,
		PaymentEventsKey: cfg.PaymentEventsKey,
	})
	ops := opskit.New(opskit.FromEnv("subscription"), db.Pool, "subscription")
	ops.QueueSQL = opskit.OutboxQueue("subscription")
	// HTTP_BIND=127.0.0.1 on a dev host; empty = all interfaces (containers).
	srv := &http.Server{Addr: os.Getenv("HTTP_BIND") + ":" + cfg.Port, Handler: obs.HTTP("subscription", ops.Wrap(mux, func(m *http.ServeMux, k *opskit.Kit) {
		httpapi.RegisterOps(m, k, &override.Handler{Store: store})
	})), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 120 * time.Second}

	go func() {
		log.Printf("subscription listening on %s", srv.Addr)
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
