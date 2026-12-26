// Glint media worker (GL-ADR-038): scans and transcodes uploads with the
// host's ffmpeg/ffprobe (FFMPEG_PATH / FFPROBE_PATH, default from PATH).
// Wakes on LISTEN publishing_jobs and polls every 5 s as a fallback; any
// number of workers can run (jobs are leased with SKIP LOCKED and a fence).
package main

import (
	"context"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"github.com/devcldkai229/glitch/libs/go/platform/s3conn"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/services/publishing/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/publishing/internal/adapters/outbound/s3store"
	"github.com/devcldkai229/glitch/services/publishing/internal/application/transcode"
	"github.com/devcldkai229/glitch/services/publishing/internal/config"
)

func tool(env, name string) string {
	if p := os.Getenv(env); p != "" {
		return p
	}
	p, err := exec.LookPath(name)
	if err != nil {
		log.Fatalf("transcoder: %s not found (set %s)", name, env)
	}
	return p
}

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set.
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "publishing", "transcoder")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if !s3conn.Enabled(cfg.S3Mode, cfg.S3Endpoint, cfg.S3Bucket) {
		log.Fatal("transcoder: S3_ENDPOINT is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	pcfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	pcfg.MaxConns = 4
	pool, err := pgwatch.Open(ctx, pcfg)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()
	objects, err := s3store.New(s3store.Config{Mode: cfg.S3Mode, Profile: cfg.S3Profile, Endpoint: cfg.S3Endpoint, Region: cfg.S3Region,
		QuarantineBucket: cfg.S3QuarantineBucket, AssetsBucket: cfg.S3Bucket,
		AccessKeyID: cfg.S3AccessKeyID, SecretAccessKey: cfg.S3SecretAccessKey})
	if err != nil {
		log.Fatalf("s3: %v", err)
	}
	host, _ := os.Hostname()
	w := &transcode.Worker{Store: &postgres.Store{Pool: pool}, Objects: objects, Name: host + ":" + time.Now().Format("150405"),
		FFmpeg: tool("FFMPEG_PATH", "ffmpeg"), FFprobe: tool("FFPROBE_PATH", "ffprobe"), TmpDir: os.TempDir()}

	wake := make(chan struct{}, 1)
	go listen(ctx, pool, wake)
	log.Printf("transcoder %s ready", w.Name)
	for ctx.Err() == nil {
		did, err := w.RunOnce(ctx)
		if err != nil {
			log.Printf("transcoder: claim: %v", err)
		}
		if did {
			continue
		}
		select {
		case <-ctx.Done():
		case <-wake:
		case <-time.After(5 * time.Second):
		}
	}
}

// listen turns NOTIFY publishing_jobs into wake-ups (reconnects on error).
func listen(ctx context.Context, pool *pgxpool.Pool, wake chan<- struct{}) {
	for ctx.Err() == nil {
		conn, err := pool.Acquire(ctx)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		if _, err := conn.Exec(ctx, "LISTEN publishing_jobs"); err != nil {
			conn.Release()
			time.Sleep(2 * time.Second)
			continue
		}
		for ctx.Err() == nil {
			if _, err := conn.Conn().WaitForNotification(ctx); err != nil {
				break
			}
			select {
			case wake <- struct{}{}:
			default:
			}
		}
		conn.Release()
	}
}
