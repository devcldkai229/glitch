package main

import (
	"context"
	"errors"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/obsgrpc"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/services/community/internal/application/discovery"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	grpcapi "github.com/devcldkai229/glitch/services/community/internal/adapters/inbound/grpcapi"
	httpapi "github.com/devcldkai229/glitch/services/community/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/cachedrepo"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/grpcx"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/s3store"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/subscriptionclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/acceptownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/archivecategory"
	"github.com/devcldkai229/glitch/services/community/internal/application/archivechannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/archivecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/banhistory"
	"github.com/devcldkai229/glitch/services/community/internal/application/banmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/cancelownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcategory"
	"github.com/devcldkai229/glitch/services/community/internal/application/createchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/createinvite"
	"github.com/devcldkai229/glitch/services/community/internal/application/createownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/createrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/deletechannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/deletecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/deleteoverride"
	"github.com/devcldkai229/glitch/services/community/internal/application/deleterole"
	"github.com/devcldkai229/glitch/services/community/internal/application/discovercommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/getchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/getcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/getmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/getpendingownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/grantrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalmemberships"
	"github.com/devcldkai229/glitch/services/community/internal/application/joincommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/kickmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/leavecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/listauditlog"
	"github.com/devcldkai229/glitch/services/community/internal/application/listbans"
	"github.com/devcldkai229/glitch/services/community/internal/application/listchannels"
	"github.com/devcldkai229/glitch/services/community/internal/application/listinvites"
	"github.com/devcldkai229/glitch/services/community/internal/application/listjoinrequests"
	"github.com/devcldkai229/glitch/services/community/internal/application/listmembers"
	"github.com/devcldkai229/glitch/services/community/internal/application/listmycommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/listoverrides"
	"github.com/devcldkai229/glitch/services/community/internal/application/listredemptions"
	"github.com/devcldkai229/glitch/services/community/internal/application/listrolemembers"
	"github.com/devcldkai229/glitch/services/community/internal/application/listroles"
	"github.com/devcldkai229/glitch/services/community/internal/application/movechannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/mypermissions"
	"github.com/devcldkai229/glitch/services/community/internal/application/ownedcommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchcategory"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchownnickname"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/previewcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/previewinvite"
	"github.com/devcldkai229/glitch/services/community/internal/application/putoverride"
	"github.com/devcldkai229/glitch/services/community/internal/application/redeeminvite"
	"github.com/devcldkai229/glitch/services/community/internal/application/reorderroles"
	"github.com/devcldkai229/glitch/services/community/internal/application/resolvejoinrequest"
	"github.com/devcldkai229/glitch/services/community/internal/application/restorechannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/restorecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/revokeinvite"
	"github.com/devcldkai229/glitch/services/community/internal/application/revokerole"
	"github.com/devcldkai229/glitch/services/community/internal/application/slugavailability"
	"github.com/devcldkai229/glitch/services/community/internal/application/unbanmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/updatecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/uploadurl"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/config"
	identityv1 "github.com/devcldkai229/glitch/services/community/internal/gen/identity/v1"
	"github.com/devcldkai229/glitch/services/community/internal/platform/cachex"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set, /metrics on loopback (METRICS_ADDR overrides).
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "community", "api")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	obs.ServeMetrics(obsCtx, "127.0.0.1:9182") // 9082 is the gRPC port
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

	repo := postgres.NewCommunityRepo(db)
	// Plan limits (Subscription #13), fail closed when configured.
	var plans ports.Entitlements
	if cfg.SubscriptionInternalURL != "" {
		plans = &subscriptionclient.Client{BaseURL: cfg.SubscriptionInternalURL, InternalKey: cfg.SubscriptionInternalKey,
			HTTP: obs.BreakerClient(3*time.Second, obs.NewBreaker("community", "subscription"))}
		log.Printf("community: plan limits from %s", cfg.SubscriptionInternalURL)
	} else {
		log.Printf("community: SUBSCRIPTION_INTERNAL_URL unset; plan limits not enforced (hard caps only)")
	}
	// Cache tier (cache-aside, epoch-invalidated by the outbox relay). Only
	// read handlers get cached; mutations check PostgreSQL directly.
	cache := cachex.FromEnv(ctx, "community:")
	defer func() { _ = cache.Close() }()
	readRepo := &cachedrepo.Repo{CommunityRepository: repo, Cache: cache, Members: repo}
	if cache != nil {
		go cache.LogStats(ctx, time.Minute)
		go rebuildBloom(ctx, cache, repo)
	}
	identityBreaker := obs.NewBreaker("community", "identity")
	users := &identityclient.Resolver{
		BaseURL:     cfg.IdentityBaseURL,
		InternalKey: cfg.IdentityInternalKey,
		Client:      obs.BreakerClient(5*time.Second, identityBreaker),
		TTL:         60 * time.Second,
	}
	if conn, err := grpcx.Dial(os.Getenv("IDENTITY_GRPC_ADDR"), cfg.IdentityInternalKey, obsgrpc.UnaryClientBreaker(identityBreaker)); err != nil {
		log.Fatalf("grpc identity: %v", err)
	} else if conn != nil {
		users.GRPC = identityv1.NewUsersServiceClient(conn)
		log.Printf("community: identity over gRPC at %s", os.Getenv("IDENTITY_GRPC_ADDR"))
	}

	var store *s3store.Client
	if cfg.S3Configured() {
		store, err = s3store.New(s3store.Config{
			Mode:            cfg.S3Mode,
			Profile:         cfg.S3Profile,
			Endpoint:        cfg.S3Endpoint,
			PresignEndpoint: cfg.S3PresignEndpoint,
			Region:          cfg.S3Region,
			Bucket:          cfg.S3Bucket,
			AccessKeyID:     cfg.S3AccessKeyID,
			SecretAccessKey: cfg.S3SecretAccessKey,
			PresignTTL:      cfg.S3PresignTTL,
		})
		if err != nil {
			log.Fatalf("s3: %v", err)
		}
	} else {
		log.Printf("s3: not configured (community asset upload disabled until S3_ENDPOINT+S3_BUCKET set)")
	}

	var uploadH *uploadurl.Handler
	if store != nil {
		uploadH = &uploadurl.Handler{Users: users, Repo: repo, Store: store}
	}

	verifier := &auth.JWKSVerifier{
		Issuer:     cfg.Issuer,
		ClientID:   cfg.ClientID,
		JWKSURL:    cfg.JWKSURL,
		TTL:        cfg.JWKSCacheTTL,
		MinRefresh: time.Minute,
		Client:     &http.Client{Timeout: 10 * time.Second},
	}

	// Internal authz use cases, shared by REST (/internal/v1/authz/*) and gRPC.
	authzCheck := &internalauthz.Handler{Repo: readRepo}
	authzBatch := &internalauthz.BatchHandler{Repo: readRepo}
	authzUsers := &internalauthz.UsersHandler{Repo: readRepo}
	authzCommunity := &internalauthz.CommunityHandler{Repo: readRepo}
	grpcSrv := grpcapi.NewGRPCServer(cfg.InternalAPIKey, &grpcapi.Server{
		Single: authzCheck, Batch: authzBatch, Users: authzUsers, Community: authzCommunity,
		Readable: &internalauthz.ReadableHandler{Repo: readRepo, Directory: repo},
		Channels: &internalauthz.ListChannelsHandler{Directory: repo},
		// Straight from Postgres: the caller is about to publish what it finds.
		MemberChannels: &internalauthz.MemberChannelsHandler{Repo: repo},
		Communities:    &internalauthz.CommunitiesHandler{Repo: repo},
	})
	go func() {
		// Loopback by default; containers set GRPC_BIND=0.0.0.0.
		addr := envOr("GRPC_BIND", "127.0.0.1") + ":" + envOr("GRPC_PORT", "9082")
		log.Printf("community gRPC (internal authz) listening on %s", addr)
		if err := grpcapi.Serve(grpcSrv, addr); err != nil {
			log.Printf("grpc: %v", err)
		}
	}()
	defer grpcSrv.GracefulStop()

	// Home & Discover (GL-ADR-033): reads over the discovery read models.
	discoveryRepo := postgres.NewDiscoveryRepo(db)
	discoveryQuery := &discovery.Query{
		Repo: discoveryRepo, Community: readRepo, Users: users,
		Guest: &discovery.GuestCatalog{Repo: repo, TTL: time.Minute},
	}
	var assets httpapi.AssetReader
	if store != nil {
		assets = store
	}
	mux := httpapi.NewMux(httpapi.Deps{
		Ready:                       func(ctx context.Context) error { return db.Pool.Ping(ctx) },
		Discovery:                   discoveryQuery,
		Assets:                      assets,
		Verifier:                    verifier,
		InternalKey:                 cfg.InternalAPIKey,
		InternalAuthz:               authzCheck,
		InternalAuthzBatch:          authzBatch,
		InternalAuthzUsers:          authzUsers,
		InternalAuthzCommunity:      authzCommunity,
		InternalReadable:            &internalauthz.ReadableHandler{Repo: readRepo, Directory: repo},
		PublicCommunities:           repo,
		TrendingGlints:              discoveryRepo,
		InternalRoleMembers:         &internalauthz.RoleMembersHandler{Repo: repo},
		InternalChannel:             &internalchannel.Handler{Repo: repo},
		InternalMemberships:         &internalmemberships.Handler{Repo: repo},
		InternalOwnedCommunities:    &ownedcommunities.Handler{Repo: repo},
		Create:                      &createcommunity.Handler{Users: users, Repo: readRepo, Plans: plans}, // adds the id to the Bloom filter
		SlugAvailability:            &slugavailability.Handler{Users: users, Repo: repo},
		Discover:                    &discovercommunities.Handler{Users: users, Repo: repo},
		Get:                         &getcommunity.Handler{Users: users, Repo: readRepo},
		Preview:                     &previewcommunity.Handler{Users: users, Repo: repo},
		Patch:                       &updatecommunity.Handler{Users: users, Repo: repo},
		Archive:                     &archivecommunity.Handler{Users: users, Repo: repo},
		Restore:                     &restorecommunity.Handler{Users: users, Repo: repo},
		Delete:                      &deletecommunity.Handler{Users: users, Repo: repo},
		Join:                        &joincommunity.Handler{Users: users, Repo: repo},
		Leave:                       &leavecommunity.Handler{Users: users, Repo: repo},
		ListMembers:                 &listmembers.Handler{Users: users, Repo: readRepo},
		GetMember:                   &getmember.Handler{Users: users, Repo: repo},
		PatchOwnNickname:            &patchownnickname.Handler{Users: users, Repo: repo},
		PatchMember:                 &patchmember.Handler{Users: users, Repo: repo},
		ListJoinRequests:            &listjoinrequests.Handler{Users: users, Repo: repo},
		ResolveJoin:                 &resolvejoinrequest.Handler{Users: users, Repo: repo},
		KickMember:                  &kickmember.Handler{Users: users, Repo: repo},
		BanMember:                   &banmember.Handler{Users: users, Repo: repo},
		UnbanMember:                 &unbanmember.Handler{Users: users, Repo: repo},
		ListBans:                    &listbans.Handler{Users: users, Repo: repo},
		BanHistory:                  &banhistory.Handler{Users: users, Repo: repo},
		ListRoles:                   &listroles.Handler{Users: users, Repo: repo},
		CreateRole:                  &createrole.Handler{Users: users, Repo: repo},
		PatchRole:                   &patchrole.Handler{Users: users, Repo: repo},
		DeleteRole:                  &deleterole.Handler{Users: users, Repo: repo},
		ReorderRoles:                &reorderroles.Handler{Users: users, Repo: repo},
		GrantRole:                   &grantrole.Handler{Users: users, Repo: repo},
		RevokeRole:                  &revokerole.Handler{Users: users, Repo: repo},
		ListRoleMembers:             &listrolemembers.Handler{Users: users, Repo: repo},
		MyPermissions:               &mypermissions.Handler{Users: users, Repo: repo},
		MyCommunities:               &listmycommunities.Handler{Users: users, Repo: readRepo},
		UploadURL:                   uploadH,
		ListChannels:                &listchannels.Handler{Users: users, Repo: readRepo},
		CreateCategory:              &createcategory.Handler{Users: users, Repo: repo},
		PatchCategory:               &patchcategory.Handler{Users: users, Repo: repo},
		ArchiveCategory:             &archivecategory.Handler{Users: users, Repo: repo},
		CreateChannel:               &createchannel.Handler{Users: users, Repo: repo, Plans: plans},
		GetChannel:                  &getchannel.Handler{Users: users, Repo: readRepo},
		PatchChannel:                &patchchannel.Handler{Users: users, Repo: repo},
		MoveChannel:                 &movechannel.Handler{Users: users, Repo: repo},
		ArchiveChannel:              &archivechannel.Handler{Users: users, Repo: repo},
		RestoreChannel:              &restorechannel.Handler{Users: users, Repo: repo},
		DeleteChannel:               &deletechannel.Handler{Users: users, Repo: repo},
		ListOverrides:               &listoverrides.Handler{Users: users, Repo: repo},
		PutOverride:                 &putoverride.Handler{Users: users, Repo: repo},
		DeleteOverride:              &deleteoverride.Handler{Users: users, Repo: repo},
		CreateInvite:                &createinvite.Handler{Users: users, Repo: repo},
		ListInvites:                 &listinvites.Handler{Users: users, Repo: repo},
		RevokeInvite:                &revokeinvite.Handler{Users: users, Repo: repo},
		PreviewInvite:               &previewinvite.Handler{Repo: repo},
		RedeemInvite:                &redeeminvite.Handler{Users: users, Repo: repo},
		ListRedemptions:             &listredemptions.Handler{Users: users, Repo: repo},
		CreateOwnershipTransfer:     &createownershiptransfer.Handler{Users: users, Repo: repo},
		AcceptOwnershipTransfer:     &acceptownershiptransfer.Handler{Users: users, Repo: repo},
		CancelOwnershipTransfer:     &cancelownershiptransfer.Handler{Users: users, Repo: repo},
		GetPendingOwnershipTransfer: &getpendingownershiptransfer.Handler{Users: users, Repo: repo},
		ListAuditLog:                &listauditlog.Handler{Users: users, Repo: repo},
	})

	ops := opskit.New(opskit.FromEnv("community"), db.Pool, "community")
	ops.QueueSQL = opskit.OutboxQueue("community")
	srv := &http.Server{
		Addr:              os.Getenv("HTTP_BIND") + ":" + cfg.Port, // HTTP_BIND=127.0.0.1 on a dev host; empty = all interfaces (containers)
		Handler:           obs.HTTP("community", ops.Wrap(mux, httpapi.RegisterOps)),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("community listening on %s", srv.Addr)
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

// rebuildBloom builds the community-id filter once per cluster (a lock keeps
// replicas from rebuilding together). Until it is ready, nothing is rejected.
func rebuildBloom(ctx context.Context, cache *cachex.Cache, repo *postgres.CommunityRepo) {
	if cache.BloomReady(ctx, cachedrepo.BloomCommunityIDs) {
		return
	}
	lock := cache.Client().SetNX(ctx, "community:bloom-rebuild:lock", "1", 5*time.Minute)
	if ok, err := lock.Result(); err != nil || !ok {
		return
	}
	n, err := repo.CountCommunities(ctx)
	if err != nil {
		obs.Logf(ctx, "bloom: count: %v", err)
		return
	}
	added, err := cache.BloomRebuild(ctx, cachedrepo.BloomCommunityIDs, max(n*2, 10_000), func(yield func(string) error) error { return repo.EachCommunityID(ctx, yield) })
	if err != nil {
		obs.Logf(ctx, "bloom: rebuild: %v", err)
		return
	}
	obs.Logf(ctx, "bloom: community ids ready (%d)", added)
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
