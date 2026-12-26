// Realtime live lane (GL-ADR-041): the Live viewers' WebSocket on its own
// port (LIVE_PORT, 8095) and its own Redis (REDIS_LIVE_URL, redis-live), so a
// burst of Live chat or reactions never slows community chat or voice. Same
// module and protocol code as the main Realtime process; a separate command so
// the host runner can start it like any worker.
package main

import (
	"context"
	"errors"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"log"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/devcldkai229/glitch/services/realtime/internal/live"
)

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set, /metrics on loopback (METRICS_ADDR overrides).
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "realtime", "live")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	obs.ServeMetrics(obsCtx, "127.0.0.1:9095")
	secret := []byte(env("LIVE_GRANT_SECRET", ""))
	if len(secret) < 32 {
		log.Fatal("live: LIVE_GRANT_SECRET (≥ 32 bytes) is required: run pnpm services:env")
	}
	opt, err := redis.ParseURL(env("REDIS_LIVE_URL", "redis://127.0.0.1:6380/0"))
	if err != nil {
		log.Fatalf("live: REDIS_LIVE_URL: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	rdb := redis.NewClient(opt)
	defer func() { _ = rdb.Close() }()
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("live: redis-live: %v", err)
	}
	host, _ := os.Hostname()
	lane := live.New(rdb, host+"-"+uuid.NewString()[:8], secret)
	go lane.RunGlobal(ctx) // LEGENDARY gifts on every live
	go lane.RunBoard(ctx)  // leaderboard hints (GL-ADR-055)
	origins := strings.Split(env("WS_ALLOWED_ORIGINS", "localhost:3000"), ",")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	// GET /live/ws?ticket=… (browsers cannot set headers on a WebSocket).
	mux.HandleFunc("GET /live/ws", func(w http.ResponseWriter, r *http.Request) {
		t, err := live.Verify(secret, r.URL.Query().Get("ticket"), time.Now())
		if err != nil {
			http.Error(w, `{"error":"unauthorized","message":"invalid or expired ticket"}`, http.StatusUnauthorized)
			return
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: origins, CompressionMode: websocket.CompressionDisabled})
		if err != nil {
			return
		}
		lane.Serve(r.Context(), conn, t)
	})
	// GET /live/board: leaderboard change hints (GL-ADR-055). No ticket: the
	// frames carry no data, pages refetch through the authenticated BFF.
	mux.HandleFunc("GET /live/board", func(w http.ResponseWriter, r *http.Request) {
		if lane.BoardWatchers() >= live.MaxBoardWatchers {
			http.Error(w, `{"error":"unavailable","message":"busy"}`, http.StatusServiceUnavailable)
			return
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: origins, CompressionMode: websocket.CompressionDisabled})
		if err != nil {
			return
		}
		lane.ServeBoard(r.Context(), conn)
	})
	srv := &http.Server{Addr: env("HTTP_BIND", "") + ":" + env("LIVE_PORT", "8095"), Handler: obs.HTTP("realtime", mux), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Printf("realtime live lane listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("live: %v", err)
		}
	}()
	// Opt-in CPU / heap profiles for load tests, loopback only (LIVE_PPROF_ADDR=127.0.0.1:6095).
	if addr := env("LIVE_PPROF_ADDR", ""); strings.HasPrefix(addr, "127.0.0.1:") {
		pm := http.NewServeMux()
		pm.HandleFunc("/debug/pprof/", pprof.Index)
		pm.HandleFunc("/debug/pprof/profile", pprof.Profile)
		go func() { log.Printf("live: pprof on %s", addr); _ = http.ListenAndServe(addr, pm) }()
	}
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
}
