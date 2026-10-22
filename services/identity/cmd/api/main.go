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

	httpapi "github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/cognito"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resendverification"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/verifyemail"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/config"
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

	cognitoClient, err := cognito.NewClient(ctx, cfg.Region, cfg.ClientID)
	if err != nil {
		log.Fatalf("cognito: %v", err)
	}

	repo := postgres.NewProfileRepo(db)
	syncH := &syncprofile.Handler{Repo: repo}
	getMeH := &getme.Handler{Sync: syncH}
	registerH := &register.Handler{Pool: cognitoClient}
	verifyH := &verifyemail.Handler{Pool: cognitoClient}
	resendH := &resendverification.Handler{Pool: cognitoClient}

	verifier := &auth.JWKSVerifier{
		Issuer:     cfg.Issuer,
		ClientID:   cfg.ClientID,
		JWKSURL:    cfg.JWKSURL,
		TTL:        cfg.JWKSCacheTTL,
		MinRefresh: time.Minute,
		Client:     &http.Client{Timeout: 10 * time.Second},
	}

	mux := httpapi.NewMux(httpapi.Deps{
		Verifier: verifier,
		GetMe:    getMeH,
		Sync:     syncH,
		Register: registerH,
		Verify:   verifyH,
		Resend:   resendH,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           mux,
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
