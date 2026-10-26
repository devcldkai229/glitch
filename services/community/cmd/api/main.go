package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	httpapi "github.com/devcldkai229/glitch/services/community/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/s3store"
	"github.com/devcldkai229/glitch/services/community/internal/application/archivecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/deletecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/discovercommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/getcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/listmycommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/previewcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/restorecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/slugavailability"
	"github.com/devcldkai229/glitch/services/community/internal/application/updatecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/uploadurl"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/config"
)

func main() {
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

	repo := postgres.NewCommunityRepo(db)
	users := &identityclient.Resolver{
		BaseURL:     cfg.IdentityBaseURL,
		InternalKey: cfg.IdentityInternalKey,
		Client:      &http.Client{Timeout: 5 * time.Second},
		TTL:         60 * time.Second,
	}

	var store *s3store.Client
	if cfg.S3Configured() {
		store, err = s3store.New(s3store.Config{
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

	mux := httpapi.NewMux(httpapi.Deps{
		Verifier:         verifier,
		Create:           &createcommunity.Handler{Users: users, Repo: repo},
		SlugAvailability: &slugavailability.Handler{Users: users, Repo: repo},
		Discover:         &discovercommunities.Handler{Users: users, Repo: repo},
		Get:              &getcommunity.Handler{Users: users, Repo: repo},
		Preview:          &previewcommunity.Handler{Users: users, Repo: repo},
		Patch:            &updatecommunity.Handler{Users: users, Repo: repo},
		Archive:          &archivecommunity.Handler{Users: users, Repo: repo},
		Restore:          &restorecommunity.Handler{Users: users, Repo: repo},
		Delete:           &deletecommunity.Handler{Users: users, Repo: repo},
		MyCommunities:    &listmycommunities.Handler{Users: users, Repo: repo},
		UploadURL:        uploadH,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           mux,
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
