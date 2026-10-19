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

	"github.com/devcldkai229/glitch/services/notification/internal/bootstrap"
	"github.com/devcldkai229/glitch/services/notification/internal/httpserver"
)

func main() {
	cfg := bootstrap.Load(bootstrap.DefaultPort)
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           httpserver.NewMux(),
		ReadHeaderTimeout: 5 * time.Second,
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

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
