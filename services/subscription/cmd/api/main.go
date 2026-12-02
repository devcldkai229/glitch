package main

import (
	"context"
	"errors"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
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
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/payos"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/billing"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/entitlements"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/manage"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/payments"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/paymentsim"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/quota"
	"github.com/devcldkai229/glitch/services/subscription/internal/auth"
	"github.com/devcldkai229/glitch/services/subscription/internal/config"
	communityv1 "github.com/devcldkai229/glitch/services/subscription/internal/gen/community/v1"
	identityv1 "github.com/devcldkai229/glitch/services/subscription/internal/gen/identity/v1"
	"github.com/devcldkai229/glitch/services/subscription/internal/platform/cachex"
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
	db, err := postgres.Open(ctx, postgres.OpenConfig{DatabaseURL: cfg.DatabaseURL, MaxConns: 10})
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()

	store := postgres.NewStore(db.Pool)
	users := &identityclient.Resolver{
		BaseURL: cfg.IdentityBaseURL, InternalKey: cfg.IdentityInternalKey,
		Client: &http.Client{Timeout: 5 * time.Second}, TTL: 10 * time.Second, // short: a suspended account must stop paying/using quickly
	}
	if conn, err := grpcx.Dial(os.Getenv("IDENTITY_GRPC_ADDR"), cfg.IdentityInternalKey); err != nil {
		log.Fatalf("grpc identity: %v", err)
	} else if conn != nil {
		users.GRPC = identityv1.NewUsersServiceClient(conn)
		log.Printf("subscription: identity over gRPC at %s", os.Getenv("IDENTITY_GRPC_ADDR"))
	}
	community := &communityclient.Client{
		BaseURL: cfg.CommunityBaseURL, InternalKey: cfg.CommunityInternalKey, HTTP: &http.Client{Timeout: 5 * time.Second},
	}
	if conn, err := grpcx.Dial(os.Getenv("COMMUNITY_GRPC_ADDR"), cfg.CommunityInternalKey); err != nil {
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

	pay := &payments.Handler{Users: users, Community: community, Subs: store, Store: store,
		FingerprintKey: []byte(cfg.CardFingerprintKey), ReturnURL: cfg.PaymentReturnURL, CancelURL: cfg.PaymentCancelURL}
	if cfg.PayOSBaseURL != "" {
		links, err := payos.New(payos.Config{BaseURL: cfg.PayOSBaseURL, ClientID: cfg.PayOSClientID,
			APIKey: cfg.PayOSAPIKey, ChecksumKey: cfg.PayOSChecksumKey})
		if err != nil {
			log.Fatalf("payos: %v", err)
		}
		pay.Links = links
		log.Printf("payments: PayOS at %s", cfg.PayOSBaseURL)
	} else {
		log.Printf("payments: PAYOS_BASE_URL unset; PayOS checkout disabled")
	}
	if cfg.CardFingerprintKey == "" {
		log.Printf("payments: PAYMENT_CARD_FINGERPRINT_KEY unset; saving cards disabled")
	}
	mux := httpapi.NewMux(httpapi.Deps{
		Pay:             pay,
		Verifier:        verifier,
		Billing:         &billing.Handler{Users: users, Community: community, Store: catalog, Usage: store, Resolver: resolver},
		Manage:          &manage.Handler{Users: users, Community: community, Store: store},
		Payments:        &paymentsim.Handler{Enabled: cfg.SimulatorEnabled, Users: users, Community: community, Store: store},
		Entitlements:    resolver,
		Quota:           &quota.Handler{Usage: store, Resolver: strictResolver},
		EntitlementsKey: cfg.EntitlementsKey,
		QuotaKey:        cfg.QuotaKey,
	})
	// HTTP_BIND=127.0.0.1 on a dev host; empty = all interfaces (containers).
	srv := &http.Server{Addr: os.Getenv("HTTP_BIND") + ":" + cfg.Port, Handler: obs.HTTP("subscription", mux), ReadHeaderTimeout: 5 * time.Second,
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
