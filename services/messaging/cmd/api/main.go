package main

import (
	"context"
	"errors"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/libs/go/platform/s3conn"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/feed"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/sticker"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	httpapi "github.com/devcldkai229/glitch/services/messaging/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/grpcx"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/redisx"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/s3store"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/subscriptionclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/batchget"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/botmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/channelactivity"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/contentdeletion"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/deletemessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/directmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/dmaccess"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/editmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/getmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/lensasset"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/listhistory"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/messagerange"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/pin"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/reaction"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/readstate"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/report"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/retention"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/revisions"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/sendmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/thread"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/typing"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/upload"
	"github.com/devcldkai229/glitch/services/messaging/internal/auth"
	"github.com/devcldkai229/glitch/services/messaging/internal/config"
	communityv1 "github.com/devcldkai229/glitch/services/messaging/internal/gen/community/v1"
	identityv1 "github.com/devcldkai229/glitch/services/messaging/internal/gen/identity/v1"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set, /metrics on loopback (METRICS_ADDR overrides).
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "messaging", "api")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	obs.ServeMetrics(obsCtx, "127.0.0.1:9083")
	cfg, err := config.Load(config.DefaultPort)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx := context.Background()
	db, err := postgres.Open(ctx, postgres.OpenConfig{DatabaseURL: cfg.DatabaseURL, MaxConns: 20, API: true})
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()

	repo := postgres.NewMessageRepo(db.Pool)
	readRepo := postgres.NewReadStateRepo(db.Pool)
	users := &identityclient.Resolver{
		BaseURL:     cfg.IdentityBaseURL,
		InternalKey: cfg.IdentityInternalKey,
		Client:      &http.Client{Timeout: 5 * time.Second},
		TTL:         60 * time.Second,
	}
	if conn, err := grpcx.Dial(os.Getenv("IDENTITY_GRPC_ADDR"), cfg.IdentityInternalKey); err != nil {
		log.Fatalf("grpc identity: %v", err)
	} else if conn != nil {
		users.GRPC = identityv1.NewUsersServiceClient(conn)
		log.Printf("messaging: identity over gRPC at %s", os.Getenv("IDENTITY_GRPC_ADDR"))
	}
	communityAuthz := &communityclient.AuthzClient{
		BaseURL:     cfg.CommunityBaseURL,
		InternalKey: cfg.CommunityInternalKey,
		Client:      &http.Client{Timeout: 5 * time.Second},
		DefaultTTL:  5 * time.Second,
		Breaker:     obs.NewBreaker("messaging", "community"),
	}
	if conn, err := grpcx.Dial(os.Getenv("COMMUNITY_GRPC_ADDR"), cfg.CommunityInternalKey); err != nil {
		log.Fatalf("grpc community: %v", err)
	} else if conn != nil {
		communityAuthz.GRPC = communityv1.NewAuthzServiceClient(conn)
		log.Printf("messaging: community over gRPC at %s", os.Getenv("COMMUNITY_GRPC_ADDR"))
	}

	// DMs (GL-ADR-031) are authorized here; every other channel goes to Community.
	dmRepo := postgres.NewDirectRepo(db.Pool)
	authz := &dmaccess.Checker{
		Community: communityAuthz, CommunityBatch: communityAuthz, DMs: dmRepo,
		Eligibility: &identityclient.DMClient{
			BaseURL: cfg.IdentityBaseURL, InternalKey: cfg.IdentityInternalKey,
			Client: &http.Client{Timeout: 3 * time.Second},
		},
	}

	var limiter interface {
		ports.SendLimiter
		ports.RateLimiter
	} = redisx.NoopLimiter{}
	rdb, err := redisx.Open(ctx, cfg.RedisURL)
	if err != nil {
		log.Printf("redis: unavailable, send limits fail-open: %v", err)
	} else if rdb != nil {
		limiter = &redisx.Limiter{Client: rdb, Send: redisx.SendPolicy{Limit: cfg.SendRateLimit, Window: cfg.SendRateWindow}}
		defer func() { _ = rdb.Close() }()
		log.Printf("redis: connected for send limits")
	} else {
		log.Printf("redis: REDIS_URL unset, send limits fail-open")
	}

	verifier := &auth.JWKSVerifier{
		Issuer:     cfg.Issuer,
		ClientID:   cfg.ClientID,
		JWKSURL:    cfg.JWKSURL,
		TTL:        cfg.JWKSCacheTTL,
		MinRefresh: time.Minute,
		Client:     &http.Client{Timeout: 10 * time.Second},
	}

	// Plan limits (Subscription #13–#16) for uploads; fail closed when configured.
	var plans ports.PlanQuota
	if u := os.Getenv("SUBSCRIPTION_INTERNAL_URL"); u != "" {
		plans = &subscriptionclient.Client{BaseURL: strings.TrimRight(u, "/"),
			ResolveKey: os.Getenv("SUBSCRIPTION_INTERNAL_API_KEY"), QuotaKey: os.Getenv("SUBSCRIPTION_QUOTA_KEY")}
		log.Printf("messaging: upload plan limits from %s", u)
	} else {
		log.Printf("messaging: SUBSCRIPTION_INTERNAL_URL unset; upload plan limits not enforced")
	}
	if err := cfg.Storage.ValidateStickerBase(); err != nil {
		log.Fatalf("config: %v", err)
	}
	stickers := &sticker.Handler{Users: users, Catalog: postgres.NewStickerRepo(db.Pool), PublicBaseURL: cfg.Storage.StickerPublicBaseURL}
	if stickers.PublicBaseURL != "" {
		log.Printf("stickers: served from CDN %s", stickers.PublicBaseURL)
	} else if cfg.Storage.Mode == s3conn.ModeAWS {
		log.Printf("stickers: STICKER_PUBLIC_BASE_URL unset; streaming from the attachments bucket")
	}
	var (
		uploads   *upload.Create
		completes *upload.Complete
		assetURLs *upload.URL
		lensFiles = &lensasset.Handler{Repo: postgres.NewAssetRepo(db.Pool)}
	)
	if st := cfg.Storage; st.Configured() {
		store, err := s3store.New(s3store.Config{
			Mode: st.Mode, Profile: st.Profile, Endpoint: st.Endpoint, PresignEndpoint: st.PresignEndpoint, Region: st.Region, Bucket: st.Bucket,
			AccessKeyID: st.AccessKeyID, SecretAccessKey: st.SecretAccessKey, PresignTTL: st.PresignTTL,
		})
		if err != nil {
			log.Fatalf("s3: %v", err)
		}
		assets := postgres.NewAssetRepo(db.Pool)
		uploads = &upload.Create{Users: users, Authz: authz, Repo: assets, Store: store, Bucket: st.Bucket, MaxBytes: st.MaxBytes, Plans: plans}
		completes = &upload.Complete{Users: users, Repo: assets, Store: store, Plans: plans}
		assetURLs = &upload.URL{Users: users, Authz: authz, Repo: assets, Store: store}
		stickers.Objects = store
		lensFiles.Store = store
		log.Printf("s3: attachments enabled (mode=%s bucket=%s)", st.Mode, st.Bucket)
	} else {
		log.Printf("s3: S3_ENDPOINT/S3_BUCKET unset, attachment routes answer 503")
	}

	threads := postgres.NewThreadRepo(db.Pool)
	reactions := postgres.NewReactionRepo(db.Pool)
	internalRepo := postgres.NewInternalRepo(db.Pool)
	for name, key := range map[string]string{
		"MESSAGING_INTERNAL_API_KEY (read #26/#27)": cfg.InternalAPIKey,
		"MESSAGING_CONTENT_DELETION_KEY (#28)":      cfg.ContentDeletionKey,
		"MESSAGING_RETENTION_KEY (retention jobs)":  cfg.RetentionKey,
		"MESSAGING_BOT_KEY (assistant replies)":     cfg.BotKey,
		"MESSAGING_LENS_KEY (Lens channel files)":   cfg.LensKey,
		"MESSAGING_MODERATION_KEY (AI moderation)":  cfg.ModerationKey,
	} {
		if key == "" {
			log.Printf("internal: %s unset, those routes answer 503", name)
		}
	}
	mux := httpapi.NewMux(httpapi.Deps{
		Ready:      func(ctx context.Context) error { return db.Pool.Ping(ctx) },
		Verifier:   verifier,
		Send:       &sendmessage.Handler{Users: users, Authz: authz, Limiter: limiter, Repo: repo, Threads: threads},
		List:       &listhistory.Handler{Users: users, Authz: authz, Repo: repo, Around: repo},
		Get:        &getmessage.Handler{Users: users, Authz: authz, Repo: repo},
		Edit:       &editmessage.Handler{Users: users, Authz: authz, Repo: repo},
		Delete:     &deletemessage.Handler{Users: users, Authz: authz, Repo: repo},
		MarkRead:   &readstate.Advance{Users: users, Authz: authz, Repo: readRepo},
		ReadStates: &readstate.Query{Users: users, Authz: authz, Repo: readRepo},
		Feed:       &feed.Handler{Users: users, Authz: authz, Repo: postgres.NewFeedRepo(db.Pool)},
		Reactions:  &reaction.Handler{Users: users, Authz: authz, Limiter: limiter, Repo: reactions},
		Reactors:   &reaction.Reactors{Users: users, Authz: authz, Repo: reactions},
		Uploads:    uploads,
		Completes:  completes,
		AssetURLs:  assetURLs,
		Stickers:   stickers,
		Revisions:  &revisions.Handler{Users: users, Authz: authz, Repo: postgres.NewRevisionRepo(db.Pool)},
		Threads:    &thread.Handler{Users: users, Authz: authz, Threads: threads, Messages: repo},
		Pins:       &pin.Handler{Users: users, Authz: authz, Pins: postgres.NewPinRepo(db.Pool), Messages: repo},
		Reports: &report.Handler{Users: users, Authz: authz, Batch: authz, Reports: postgres.NewReportRepo(db.Pool), Messages: repo,
			Limiter: limiter, Delete: &deletemessage.Handler{Users: users, Authz: authz, Repo: repo}},

		DMs:                &directmessage.Handler{Users: users, Repo: dmRepo, Access: authz},
		Typing:             &typing.Handler{Users: users, Access: authz, Limiter: limiter, Publisher: &redisx.TypingPublisher{Client: rdb}},
		ClearReactions:     &reaction.Clear{Users: users, Authz: authz, Repo: internalRepo},
		InternalKey:        cfg.InternalAPIKey,
		ContentDeletionKey: cfg.ContentDeletionKey,
		RetentionKey:       cfg.RetentionKey,
		BotKey:             cfg.BotKey,
		Bot:                &botmessage.Handler{Repo: repo},
		LensKey:            cfg.LensKey,
		LensAssets:         lensFiles,
		ModerationKey:      cfg.ModerationKey,
		LastSeqs:           &channelactivity.Handler{Repo: internalRepo},
		UserReadStates:     &channelactivity.ReadStates{Repo: readRepo},
		BatchGet:           &batchget.Handler{Repo: internalRepo, Messages: repo},
		Range:              &messagerange.Handler{Repo: internalRepo},
		ContentDeletion:    &contentdeletion.Handler{Repo: internalRepo},
		Retention:          &retention.Enqueue{Repo: internalRepo},
	})

	ops := opskit.New(opskit.FromEnv("messaging"), db.Pool, "messaging")
	ops.QueueSQL = opskit.OutboxQueue("messaging")
	srv := &http.Server{
		Addr:              os.Getenv("HTTP_BIND") + ":" + cfg.Port, // HTTP_BIND=127.0.0.1 on a dev host; empty = all interfaces (containers)
		Handler:           obs.HTTP("messaging", ops.Wrap(mux, func(m *http.ServeMux, k *opskit.Kit) { httpapi.RegisterOps(m, k, repo, postgres.ResolveReportsTx) })),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("messaging listening on %s", srv.Addr)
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
