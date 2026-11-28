package main

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/services/publishing/internal/config"
)

// register wires the feature routes. Milestones add their use cases here so
// main.go stays the process shell.
func register(_ context.Context, _ config.Config, _ *pgxpool.Pool) func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
	return nil
}
