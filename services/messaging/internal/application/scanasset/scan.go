// Package scanasset is the D-M3 scanner STUB. It is NOT an antivirus: it only
// checks that the stored bytes look like the declared, allowlisted MIME type
// (net/http content sniffing + image header decode) and records image size.
// A real AV (ClamAV) needs its own ADR.
package scanasset

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // register decoders for DecodeConfig
	_ "image/jpeg" //
	_ "image/png"  //
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/asset"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

const (
	// probeBytes is enough for MIME sniffing (512 B) and most image headers.
	probeBytes   = 64 << 10
	defaultBatch = 20
	defaultLease = time.Minute
)

// Handler leases PENDING assets, inspects them outside any transaction, and
// writes one verdict per asset in a short statement.
type Handler struct {
	Repo  ports.AssetRepository
	Store ports.ObjectStore
	Batch int
	Lease time.Duration
}

// RunOnce processes one leased batch and returns how many verdicts were written.
// A transient storage error leaves the asset PENDING: the lease expires and it is
// retried, up to asset.ScanMaxAttempts, then FAILED.
func (h *Handler) RunOnce(ctx context.Context) (int, error) {
	batch, lease := h.Batch, h.Lease
	if batch <= 0 {
		batch = defaultBatch
	}
	if lease <= 0 {
		lease = defaultLease
	}
	jobs, err := h.Repo.LeaseScanJobs(ctx, batch, lease)
	if err != nil {
		return 0, fmt.Errorf("scanasset: lease: %w", err)
	}
	done := 0
	for _, job := range jobs {
		verdict, ok := h.inspect(ctx, job)
		if !ok {
			continue
		}
		if err := h.Repo.FinishScan(ctx, verdict); err != nil {
			return done, fmt.Errorf("scanasset: finish %s: %w", job.ID, err)
		}
		done++
	}
	return done, nil
}

func (h *Handler) inspect(ctx context.Context, job ports.ScanJob) (ports.ScanVerdict, bool) {
	v := ports.ScanVerdict{ID: job.ID}
	head, err := h.Store.GetObjectHeadBytes(ctx, job.ObjectKey, probeBytes)
	switch {
	case errors.Is(err, ports.ErrObjectMissing):
		v.ScanState = string(message.ScanStateFailed)
		return v, true
	case err != nil:
		if job.Attempts >= asset.ScanMaxAttempts {
			obs.Logf(ctx, "scanasset: %s failed after %d attempts: %v", job.ID, job.Attempts, err)
			v.ScanState = string(message.ScanStateFailed)
			return v, true
		}
		return v, false // retry after the lease expires
	}
	v.ScanState, v.WidthPx, v.HeightPx = Classify(job.ContentType, head)
	return v, true
}

// Classify returns CLEAN when the sniffed type equals the declared allowlisted
// type, QUARANTINED otherwise; images also report their dimensions when readable.
func Classify(declared string, head []byte) (state string, width, height *int32) {
	want, err := asset.CheckContentType(declared)
	if err != nil {
		return string(message.ScanStateQuarantined), nil, nil
	}
	if got := asset.NormalizeContentType(http.DetectContentType(head)); got != want {
		return string(message.ScanStateQuarantined), nil, nil
	}
	if asset.IsImage(want) {
		// Truncated headers (large EXIF) or webp (no std decoder) simply yield no size.
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(head)); err == nil {
			w, h := int32(cfg.Width), int32(cfg.Height)
			width, height = &w, &h
		}
	}
	return string(message.ScanStateClean), width, height
}
