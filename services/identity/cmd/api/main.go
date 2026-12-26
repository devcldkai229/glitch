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

	grpcapi "github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/grpcapi"
	httpapi "github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/cachedrepo"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/googleoidc"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/localauth"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/oauthstate"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/resendmail"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/s3store"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/smtpmail"
	"github.com/devcldkai229/glitch/services/identity/internal/application/acceptfriend"
	"github.com/devcldkai229/glitch/services/identity/internal/application/avatar"
	"github.com/devcldkai229/glitch/services/identity/internal/application/canceldeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/checkblocks"
	"github.com/devcldkai229/glitch/services/identity/internal/application/completeonboarding"
	"github.com/devcldkai229/glitch/services/identity/internal/application/confirmreset"
	"github.com/devcldkai229/glitch/services/identity/internal/application/createblock"
	"github.com/devcldkai229/glitch/services/identity/internal/application/dmeligibility"
	"github.com/devcldkai229/glitch/services/identity/internal/application/follows"
	"github.com/devcldkai229/glitch/services/identity/internal/application/forgotpassword"
	"github.com/devcldkai229/glitch/services/identity/internal/application/friendrelation"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getonboarding"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getpreferences"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getuserstatus"
	"github.com/devcldkai229/glitch/services/identity/internal/application/handleavailability"
	"github.com/devcldkai229/glitch/services/identity/internal/application/interests"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listblocks"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listfriends"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listsessions"
	"github.com/devcldkai229/glitch/services/identity/internal/application/login"
	"github.com/devcldkai229/glitch/services/identity/internal/application/managesessions"
	"github.com/devcldkai229/glitch/services/identity/internal/application/oauthgoogle"
	"github.com/devcldkai229/glitch/services/identity/internal/application/provision"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/application/removefriend"
	"github.com/devcldkai229/glitch/services/identity/internal/application/requestdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/requestfriend"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resendverification"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resolvebatch"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resolvebyoidc"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/unblock"
	"github.com/devcldkai229/glitch/services/identity/internal/application/updatepreferences"
	"github.com/devcldkai229/glitch/services/identity/internal/application/updateprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/verifyemail"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/config"
	"github.com/devcldkai229/glitch/services/identity/internal/platform/cachex"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set, /metrics on loopback (METRICS_ADDR overrides).
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "identity", "api")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	obs.ServeMetrics(obsCtx, "127.0.0.1:9181") // 9081 is the gRPC port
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

	// Token issuer (GL-ADR-065): Identity signs access tokens; no external IdP.
	signer, err := localauth.NewSigner(localauth.SignerConfig{
		Issuer:       cfg.Issuer,
		ClientID:     cfg.ClientID,
		AccessTTL:    cfg.AccessTTL,
		KeyFile:      cfg.SigningKeyFile,
		PreviousKeys: cfg.PreviousKeyFiles,
	})
	if err != nil {
		log.Fatalf("auth: %v", err)
	}
	hasher, err := localauth.NewHasher(4)
	if err != nil {
		log.Fatalf("auth: %v", err)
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
		log.Printf("s3: not configured (avatar upload disabled until S3_ENDPOINT+S3_BUCKET set)")
	}

	pgProfiles := postgres.NewProfileRepo(db)
	// Cache tier: profile reads are cached, every profile write evicts.
	cache := cachex.FromEnv(ctx, "identity:")
	defer func() { _ = cache.Close() }()
	repo := &cachedrepo.Profiles{ProfileRepository: pgProfiles, Cache: cache}
	if cache != nil {
		go cache.LogStats(ctx, time.Minute)
		go rebuildHandleBloom(ctx, cache, pgProfiles)
	}
	interestRepo := postgres.NewInterestRepo(db)
	prefRepo := postgres.NewPreferenceRepo(db)
	blockRepo := postgres.NewBlockRepo(db)
	friendRepo := postgres.NewFriendshipRepo(db)
	followRepo := postgres.NewFollowRepo(db)
	followDeps := follows.Deps{Profiles: repo, Follows: followRepo}
	sessionRepo := postgres.NewSessionRepo(db)
	deletionRepo := &cachedrepo.Deletions{DeletionRequestRepository: postgres.NewDeletionRepo(db), Profiles: repo}
	syncH := &syncprofile.Handler{Repo: repo, Preferences: prefRepo}
	getMeH := &getme.Handler{Repo: repo, Sync: syncH}
	provisionH := &provision.Handler{Sync: syncH}
	getProfileH := &getprofile.Handler{Repo: repo, Friends: friendRepo, Blocks: blockRepo}
	handleAvailH := &handleavailability.Handler{Repo: repo}
	getPrefsH := &getpreferences.Handler{Profiles: repo, Preferences: prefRepo}
	updatePrefsH := &updatepreferences.Handler{
		Profiles: repo, Preferences: prefRepo, PrivacyPolicyVersion: cfg.PrivacyPolicyVersion,
	}
	createBlockH := &createblock.Handler{Profiles: repo, Blocks: blockRepo}
	listBlocksH := &listblocks.Handler{Profiles: repo, Blocks: blockRepo}
	unblockH := &unblock.Handler{Profiles: repo, Blocks: blockRepo}
	listSessionsH := &listsessions.Handler{Profiles: repo, Sessions: sessionRepo}
	requestDeletionH := &requestdeletion.Handler{
		Profiles: repo, Deletions: deletionRepo, GraceDays: cfg.AccountDeletionGraceDays,
		// Fail closed: without Community the guard answers 503, never "no communities".
		Ownership: &communityclient.Client{BaseURL: cfg.CommunityInternalURL, InternalKey: cfg.CommunityInternalKey,
			HTTP: obs.BreakerClient(5*time.Second, obs.NewBreaker("identity", "community"))},
	}
	getDeletionH := &getdeletion.Handler{Profiles: repo, Deletions: deletionRepo}
	cancelDeletionH := &canceldeletion.Handler{Profiles: repo, Deletions: deletionRepo}
	resolveBatchH := &resolvebatch.Handler{Profiles: repo}
	resolveByOIDCH := &resolvebyoidc.Handler{Profiles: repo}
	checkBlocksH := &checkblocks.Handler{Blocks: blockRepo}
	// Internal lookups over gRPC (GL-ADR-027), same use cases as REST.
	grpcSrv := grpcapi.NewGRPCServer(cfg.InternalAPIKey, &grpcapi.Server{Resolve: resolveByOIDCH, Blocks: checkBlocksH})
	go func() {
		// Loopback by default; containers set GRPC_BIND=0.0.0.0.
		addr := envOr("GRPC_BIND", "127.0.0.1") + ":" + envOr("GRPC_PORT", "9081")
		log.Printf("identity gRPC (internal users) listening on %s", addr)
		if err := grpcapi.Serve(grpcSrv, addr); err != nil {
			log.Printf("grpc: %v", err)
		}
	}()
	defer grpcSrv.GracefulStop()
	getUserStatusH := &getuserstatus.Handler{Profiles: repo}
	// Mail for verification/reset codes: SMTP (Mailpit in dev) or Resend.
	var mail ports.TransactionalEmail
	switch {
	case cfg.SMTPConfigured():
		m, err := smtpmail.New(smtpmail.Config{Addr: cfg.SMTPAddr, From: cfg.SMTPFrom, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword})
		if err != nil {
			log.Fatalf("smtp: %v", err)
		}
		mail = m
	case cfg.ResendConfigured():
		m, err := resendmail.New(cfg.ResendAPIKey, cfg.ResendFromEmail)
		if err != nil {
			log.Fatalf("resend: %v", err)
		}
		mail = m
	default:
		log.Printf("mail: not configured (register and password reset answer 503 until SMTP_ADDR or RESEND_API_KEY is set)")
	}
	authStore := localauth.NewStore(db.Pool)
	credentials := &localauth.Provider{
		Store: authStore, Hasher: hasher, Signer: signer,
		Mail: mail, RefreshTTL: cfg.RefreshTTL,
	}
	staffMail, _ := mail.(ports.StaffMailer) // nil without a mail adapter
	// Expired refresh tokens and email codes are deleted in batches; stopped on shutdown.
	purgeCtx, stopPurge := context.WithCancel(context.Background())
	defer stopPurge()
	go (&localauth.Purger{Store: authStore}).Run(purgeCtx)
	registerH := &register.Handler{Pool: credentials}
	verifyH := &verifyemail.Handler{Pool: credentials}
	resendH := &resendverification.Handler{Pool: credentials}
	loginH := &login.Handler{Pool: credentials}
	forgotH := &forgotpassword.Handler{Pool: credentials}
	confirmResetH := &confirmreset.Handler{Pool: credentials, Mail: mail}
	updateH := &updateprofile.Handler{Repo: repo}
	listTopicsH := &interests.ListTopicsHandler{Interests: interestRepo}
	getInterestsH := &interests.GetHandler{Profiles: repo, Interests: interestRepo}
	putInterestsH := &interests.PutHandler{Profiles: repo, Interests: interestRepo}
	getOnboardingH := &getonboarding.Handler{Profiles: repo, Interests: interestRepo}
	completeH := &completeonboarding.Handler{Repo: repo}
	avatarDiceBear := &avatar.DiceBearHandler{Profiles: repo}

	var avatarIntent *avatar.IntentHandler
	var avatarComplete *avatar.CompleteHandler
	var avatarAccess *avatar.AccessHandler
	if store != nil {
		avatarIntent = &avatar.IntentHandler{Profiles: repo, Store: store}
		avatarComplete = &avatar.CompleteHandler{Profiles: repo, Store: store}
		avatarAccess = &avatar.AccessHandler{Profiles: repo, Store: store}
	}

	// Google sign-in needs Redis for the one-time state and login codes.
	var googleH *oauthgoogle.Handler
	switch {
	case !cfg.GoogleConfigured():
		log.Printf("google sign-in: disabled (GOOGLE_CLIENT_ID/GOOGLE_CLIENT_SECRET unset)")
	case cache == nil:
		log.Printf("google sign-in: disabled (needs CACHE_REDIS_ADDRS for state)")
	default:
		gc, err := googleoidc.New(googleoidc.Config{
			ClientID: cfg.GoogleClientID, ClientSecret: cfg.GoogleClientSecret, RedirectURL: cfg.GoogleRedirectURL,
			HostedDomain: cfg.GoogleHostedDomain,
			HTTP:         obs.BreakerClient(10*time.Second, obs.NewBreaker("identity", "google")),
		})
		if err != nil {
			log.Fatalf("google: %v", err)
		}
		googleH = &oauthgoogle.Handler{
			Google: gc, Store: &oauthstate.Redis{Client: cache.Client()},
			Accounts: credentials, Sessions: credentials, WebBaseURL: cfg.WebBaseURL,
		}
	}

	verifier := &auth.KeySetVerifier{Issuer: cfg.Issuer, ClientID: cfg.ClientID, Key: signer.PublicKey}

	mux := httpapi.NewMux(httpapi.Deps{
		Ready:              func(ctx context.Context) error { return db.Pool.Ping(ctx) },
		Verifier:           verifier,
		Tokens:             credentials,
		JWKS:               signer.JWKS,
		Issuer:             cfg.Issuer,
		JWKSURI:            cfg.PublicJWKSURL,
		Google:             googleH,
		InternalKey:        cfg.InternalAPIKey,
		GetMe:              getMeH,
		Sync:               syncH,
		Provision:          provisionH,
		GetProfile:         getProfileH,
		HandleAvailability: handleAvailH,
		Register:           registerH,
		Verify:             verifyH,
		Resend:             resendH,
		Login:              loginH,
		ForgotPassword:     forgotH,
		ConfirmReset:       confirmResetH,
		UpdateProfile:      updateH,
		GetPreferences:     getPrefsH,
		UpdatePreferences:  updatePrefsH,
		CreateBlock:        createBlockH,
		ListBlocks:         listBlocksH,
		Unblock:            unblockH,
		ListSessions:       listSessionsH,
		ManageSessions:     &managesessions.Handler{Profiles: repo, Sessions: sessionRepo},
		GetDeletion:        getDeletionH,
		CancelDeletion:     cancelDeletionH,
		RequestDeletion:    requestDeletionH,
		ResolveBatch:       resolveBatchH,
		CheckBlocks:        checkBlocksH,
		ResolveByOIDC:      resolveByOIDCH,
		GetUserStatus:      getUserStatusH,
		ListTopics:         listTopicsH,
		GetInterests:       getInterestsH,
		PutInterests:       putInterestsH,
		GetOnboarding:      getOnboardingH,
		CompleteOnboarding: completeH,
		AvatarIntent:       avatarIntent,
		AvatarComplete:     avatarComplete,
		AvatarDiceBear:     avatarDiceBear,
		AvatarAccess:       avatarAccess,
		Friends: httpapi.FriendDeps{
			Request:  &requestfriend.Handler{Profiles: repo, Friends: friendRepo},
			Accept:   &acceptfriend.Handler{Profiles: repo, Friends: friendRepo},
			Remove:   &removefriend.Handler{Profiles: repo, Friends: friendRepo},
			List:     &listfriends.Handler{Profiles: repo, Friends: friendRepo},
			Relation: &friendrelation.Handler{Profiles: repo, Friends: friendRepo},
			DM:       &dmeligibility.Handler{Friends: friendRepo},
		},
		Ops: wireOps(purgeCtx, cfg, db, signer, staffMail, repo.EvictUser),
		Follows: httpapi.FollowDeps{
			Follow:    &follows.FollowHandler{Deps: followDeps},
			Accept:    &follows.AcceptHandler{Deps: followDeps},
			Remove:    &follows.RemoveHandler{Deps: followDeps},
			List:      &follows.ListHandler{Deps: followDeps},
			Relation:  &follows.RelationHandler{Deps: followDeps},
			Check:     &follows.CheckHandler{Follows: followRepo},
			Following: &follows.FollowingHandler{Follows: followRepo},
		},
	})

	srv := &http.Server{
		Addr:              os.Getenv("HTTP_BIND") + ":" + cfg.Port, // HTTP_BIND=127.0.0.1 on a dev host; empty = all interfaces (containers)
		Handler:           obs.HTTP("identity", mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("identity listening on %s issuer=%s", srv.Addr, cfg.Issuer)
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

// rebuildHandleBloom builds the handle filter once per cluster.
func rebuildHandleBloom(ctx context.Context, cache *cachex.Cache, src *postgres.ProfileRepo) {
	if cache.BloomReady(ctx, cachedrepo.BloomHandles) {
		return
	}
	if ok, err := cache.Client().SetNX(ctx, "identity:bloom-rebuild:lock", "1", 5*time.Minute).Result(); err != nil || !ok {
		return
	}
	n, err := src.CountProfiles(ctx)
	if err != nil {
		obs.Logf(ctx, "bloom: count: %v", err)
		return
	}
	added, err := cache.BloomRebuild(ctx, cachedrepo.BloomHandles, max(n*2, 10_000), func(yield func(string) error) error {
		return src.EachHandle(ctx, yield)
	})
	if err != nil {
		obs.Logf(ctx, "bloom: rebuild: %v", err)
		return
	}
	obs.Logf(ctx, "bloom: handles ready (%d)", added)
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
