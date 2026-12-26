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

	httpapi "github.com/devcldkai229/glitch/services/realtime/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/inbound/ws"
	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/outbound/grpcx"
	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/outbound/redisx"
	"github.com/devcldkai229/glitch/services/realtime/internal/admission"
	"github.com/devcldkai229/glitch/services/realtime/internal/application/issueticket"
	"github.com/devcldkai229/glitch/services/realtime/internal/auth"
	"github.com/devcldkai229/glitch/services/realtime/internal/config"
	communityv1 "github.com/devcldkai229/glitch/services/realtime/internal/gen/community/v1"
	identityv1 "github.com/devcldkai229/glitch/services/realtime/internal/gen/identity/v1"
	"github.com/devcldkai229/glitch/services/realtime/internal/hub"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set, /metrics on loopback (METRICS_ADDR overrides).
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "realtime", "api")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	obs.ServeMetrics(obsCtx, "127.0.0.1:9084")
	cfg, err := config.Load(config.DefaultPort)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	rdb, err := redisx.Open(ctx, cfg.RedisURL)
	if err != nil {
		log.Fatalf("redis: %v", err)
	}
	defer func() { _ = rdb.Close() }()

	pubsub := redisx.NewPubSub(ctx, rdb)
	defer func() { _ = pubsub.Close() }()
	h := hub.New(pubsub, hub.Options{SendQueue: cfg.SendQueue})

	runCtx, cancelRun := context.WithCancel(context.Background())
	defer cancelRun()
	go pubsub.Run(runCtx, h)

	verifier := &auth.JWKSVerifier{
		Issuer: cfg.Issuer, ClientID: cfg.ClientID, JWKSURL: cfg.JWKSURL, TTL: cfg.JWKSCacheTTL,
		Client: &http.Client{Timeout: 10 * time.Second},
	}
	users := &identityclient.Resolver{
		BaseURL: cfg.IdentityBaseURL, InternalKey: cfg.IdentityInternalKey,
		Client: &http.Client{Timeout: 5 * time.Second}, TTL: 60 * time.Second,
	}
	if conn, err := grpcx.Dial(os.Getenv("IDENTITY_GRPC_ADDR"), cfg.IdentityInternalKey); err != nil {
		log.Fatalf("grpc identity: %v", err)
	} else if conn != nil {
		users.GRPC = identityv1.NewUsersServiceClient(conn)
		log.Printf("realtime: identity over gRPC at %s", os.Getenv("IDENTITY_GRPC_ADDR"))
	}
	authz := &communityclient.BatchAuthz{
		BaseURL: cfg.CommunityBaseURL, InternalKey: cfg.CommunityInternalKey,
		Client: &http.Client{Timeout: 5 * time.Second}, DefaultTTL: 5 * time.Second,
		Breaker: obs.NewBreaker("realtime", "community"),
	}
	if conn, err := grpcx.Dial(os.Getenv("COMMUNITY_GRPC_ADDR"), cfg.CommunityInternalKey); err != nil {
		log.Fatalf("grpc community: %v", err)
	} else if conn != nil {
		authz.GRPC = communityv1.NewAuthzServiceClient(conn)
		log.Printf("realtime: community over gRPC at %s", os.Getenv("COMMUNITY_GRPC_ADDR"))
	}
	tickets := &redisx.TicketStore{Client: rdb}
	presence := &redisx.Presence{Client: rdb}
	// Kicks, bans and role/override changes on rt:comm re-check live subscriptions.
	revalidator := &ws.Revalidator{Hub: h, Authz: authz}
	h.SetPermissionHook(revalidator.Handle)

	srv := &http.Server{
		Addr: os.Getenv("HTTP_BIND") + ":" + cfg.Port, // HTTP_BIND=127.0.0.1 on a dev host; empty = all interfaces (containers)
		Handler: obs.HTTP("realtime", httpapi.NewMux(httpapi.Deps{
			Verifier: verifier,
			IssueTicket: &issueticket.Handler{
				Users: users, Tickets: tickets, TTL: cfg.TicketTTL, WSURL: cfg.WSPublicURL,
			},
			Tickets: tickets, Hub: h, Authz: authz, Presence: presence, Ephemeral: presence,
			AllowedOrigins: cfg.AllowedOrigins, MaxFrame: cfg.MaxFrame, MaxSubs: cfg.MaxSubs,
			Heartbeat: cfg.Heartbeat, IdleTimeout: cfg.IdleTimeout,
			// Every subscription is re-authorized every 2 minutes and after reauth.
			Recheck: revalidator.Recheck, RecheckEvery: 2 * time.Minute,
			Admission: admission.New(cfg.AdmissionRate), InternalKey: cfg.InternalKey,
		})),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("realtime listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("realtime: draining %d connections", h.ClientCount())

	// Shutdown does not track hijacked (WebSocket) connections, so the hub drains them itself.
	drainCtx, cancelDrain := context.WithTimeout(context.Background(), cfg.DrainTimeout)
	defer cancelDrain()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		if err := srv.Shutdown(drainCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()
	h.Drain(drainCtx)
	<-shutdownDone
	cancelRun()
}
