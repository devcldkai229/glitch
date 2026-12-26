// Package transcode is the Glint media worker (GL-ADR-038): it leases a job,
// SCANs the quarantined upload (size, magic bytes, ffprobe: kind, codec,
// dimensions, duration limits) and TRANSCODEs it into web renditions with
// ffmpeg (re-encoding also strips EXIF/GPS metadata), stores them in the
// assets bucket and lets the store publish every Glint that was waiting.
//
// The file type is decided from the bytes, never the extension or the
// declared content type; anything that is not a known image, video or audio
// container is rejected (SVG, HTML and archives included).
package transcode

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Store is the slice of ports.Store the worker needs.
type Store interface {
	ClaimJob(ctx context.Context, worker string, lease time.Duration, now time.Time) (ports.Job, bool, error)
	GetAsset(ctx context.Context, id uuid.UUID) (ports.Asset, error)
	ScanDone(ctx context.Context, j ports.Job, p ports.ProbeResult, now time.Time) error
	TranscodeDone(ctx context.Context, j ports.Job, outs []ports.RenditionOut, posterKey *string, now time.Time) error
	JobFailed(ctx context.Context, j ports.Job, code string, retry bool, now time.Time) error
}

// Objects moves bytes between the buckets and local files.
type Objects interface {
	DownloadUpload(ctx context.Context, key, path string, max int64) (int64, error)
	UploadAsset(ctx context.Context, key, contentType, path string) (int64, error)
}

// Worker runs jobs.
type Worker struct {
	Store   Store
	Objects Objects
	Name    string
	FFmpeg  string
	FFprobe string
	TmpDir  string
	Lease   time.Duration
}

// errReject: the content is not acceptable (no retry).
var errReject = errors.New("transcode: rejected content")

// RunOnce claims and runs one job; false when nothing was due.
func (w *Worker) RunOnce(ctx context.Context) (bool, error) {
	lease := w.Lease
	if lease <= 0 {
		lease = 10 * time.Minute
	}
	j, ok, err := w.Store.ClaimJob(ctx, w.Name, lease, time.Now().UTC())
	if err != nil || !ok {
		return false, err
	}
	jctx, cancel := context.WithTimeout(ctx, lease-30*time.Second)
	defer cancel()
	err = w.run(jctx, j)
	now := time.Now().UTC()
	switch {
	case err == nil:
	case errors.Is(err, ports.ErrConflict):
		obs.Logf(ctx, "transcoder: job %s fenced off (a newer lease owns it)", j.ID)
	case errors.Is(err, errReject):
		obs.Logf(ctx, "transcoder: job %s asset %s rejected: %v", j.ID, j.AssetID, err)
		_ = w.Store.JobFailed(ctx, j, "rejected_content", false, now)
	default:
		obs.Logf(ctx, "transcoder: job %s asset %s failed (attempt %d): %v", j.ID, j.AssetID, j.Attempts, err)
		_ = w.Store.JobFailed(ctx, j, "processing_failed", true, now)
	}
	return true, nil
}

func (w *Worker) run(ctx context.Context, j ports.Job) error {
	a, err := w.Store.GetAsset(ctx, j.AssetID)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(w.TmpDir, "glint-"+j.AssetID.String()+"-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	src := filepath.Join(dir, "source")
	if _, err := w.Objects.DownloadUpload(ctx, a.QuarantineKey, src, MaxBytes(a.Kind)); err != nil {
		return fmt.Errorf("%w: download: %v", errReject, err)
	}
	switch j.Type {
	case "SCAN":
		p, err := w.scan(ctx, a.Kind, src)
		if err != nil {
			return err
		}
		return w.Store.ScanDone(ctx, j, p, time.Now().UTC())
	case "TRANSCODE":
		outs, poster, err := w.transcode(ctx, a, j, src, dir)
		if err != nil {
			return err
		}
		return w.Store.TranscodeDone(ctx, j, outs, poster, time.Now().UTC())
	}
	return fmt.Errorf("transcode: unknown job type %q", j.Type)
}

// MaxBytes is the size cap per media kind.
func MaxBytes(kind string) int64 {
	switch kind {
	case glint.KindVideo:
		return glint.MaxVideoBytes
	case glint.KindAudio:
		return glint.MaxAudioBytes
	}
	return glint.MaxImageBytes
}

// Sniff decides the media kind and content type from the first bytes.
func Sniff(head []byte) (kind, contentType string, ok bool) {
	ct := http.DetectContentType(head)
	switch ct {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return glint.KindImage, ct, true
	case "video/mp4", "video/webm":
		return glint.KindVideo, ct, true
	case "audio/mpeg", "audio/wave", "application/ogg", "audio/aiff":
		return glint.KindAudio, ct, true
	}
	// ISO BMFF (mp4 / mov / m4a): "ftyp" at offset 4 with a known brand.
	if len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")) {
		switch string(head[8:12]) {
		case "M4A ", "M4B ":
			return glint.KindAudio, "audio/mp4", true
		case "qt  ":
			return glint.KindVideo, "video/quicktime", true
		default:
			return glint.KindVideo, "video/mp4", true
		}
	}
	return "", "", false
}

type probeOut struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		CodecName string `json:"codec_name"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func (w *Worker) probe(ctx context.Context, path string) (probeOut, error) {
	var out probeOut
	cmd := exec.CommandContext(ctx, w.FFprobe, "-v", "error", "-print_format", "json", "-show_streams", "-show_format", path)
	raw, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("%w: ffprobe: %v", errReject, err)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("%w: ffprobe output", errReject)
	}
	return out, nil
}

func (w *Worker) scan(ctx context.Context, declared, src string) (ports.ProbeResult, error) {
	f, err := os.Open(src)
	if err != nil {
		return ports.ProbeResult{}, err
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	f.Close()
	kind, ct, ok := Sniff(head[:n])
	if !ok || kind != declared {
		return ports.ProbeResult{}, fmt.Errorf("%w: bytes are not a %s", errReject, declared)
	}
	p, err := w.probe(ctx, src)
	if err != nil {
		return ports.ProbeResult{}, err
	}
	res := ports.ProbeResult{ContentType: ct}
	var hasVideo, hasAudio bool
	for _, s := range p.Streams {
		switch s.CodecType {
		case "video":
			if !hasVideo && s.Width > 0 && s.Height > 0 {
				wv, hv := s.Width, s.Height
				res.Width, res.Height = &wv, &hv
			}
			hasVideo = true
		case "audio":
			hasAudio = true
		}
	}
	if d, err := strconv.ParseFloat(p.Format.Duration, 64); err == nil && d > 0 {
		ms := int(d * 1000)
		res.DurationMS = &ms
	}
	switch kind {
	case glint.KindImage:
		if !hasVideo || res.Width == nil || *res.Width > 12000 || *res.Height > 12000 {
			return res, fmt.Errorf("%w: image dimensions", errReject)
		}
	case glint.KindVideo:
		if !hasVideo || res.DurationMS == nil || *res.DurationMS > glint.MaxVideoSeconds*1000 {
			return res, fmt.Errorf("%w: video stream or duration", errReject)
		}
	case glint.KindAudio:
		if !hasAudio || res.DurationMS == nil || *res.DurationMS > glint.MaxAudioSeconds*1000 {
			return res, fmt.Errorf("%w: audio stream or duration", errReject)
		}
	}
	return res, nil
}

type profile struct {
	key, ext, ct, codec string
	args                []string
}

func profiles(kind string) []profile {
	switch kind {
	case glint.KindImage:
		return []profile{
			{"display", "jpg", "image/jpeg", "mjpeg", []string{"-vf", "scale='min(2048,iw)':-2", "-frames:v", "1", "-q:v", "3"}},
			{"thumb", "jpg", "image/jpeg", "mjpeg", []string{"-vf", "scale='min(480,iw)':-2", "-frames:v", "1", "-q:v", "5"}},
		}
	case glint.KindVideo:
		v := func(h, crf, abr string) []string {
			return []string{"-map", "0:v:0", "-map", "0:a:0?", "-vf", "scale=-2:'min(" + h + ",ih)'", "-c:v", "libx264", "-preset", "veryfast",
				"-crf", crf, "-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", abr, "-movflags", "+faststart"}
		}
		return []profile{
			{"720p", "mp4", "video/mp4", "h264", v("720", "23", "128k")},
			{"360p", "mp4", "video/mp4", "h264", v("360", "27", "96k")},
		}
	case glint.KindAudio:
		return []profile{{"aac", "m4a", "audio/mp4", "aac", []string{"-vn", "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart"}}}
	}
	return nil
}

func sum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (w *Worker) ffmpeg(ctx context.Context, args ...string) error {
	base := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}
	cmd := exec.CommandContext(ctx, w.FFmpeg, append(base, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := stderr.String()
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return fmt.Errorf("ffmpeg: %v: %s", err, msg)
	}
	return nil
}

func (w *Worker) transcode(ctx context.Context, a ports.Asset, j ports.Job, src, dir string) ([]ports.RenditionOut, *string, error) {
	prefix := fmt.Sprintf("glints/media/%s/%d/", a.ID, j.Revision)
	var outs []ports.RenditionOut
	for _, p := range profiles(a.Kind) {
		dst := filepath.Join(dir, p.key+"."+p.ext)
		args := append([]string{"-i", src, "-map_metadata", "-1"}, p.args...)
		if err := w.ffmpeg(ctx, append(args, dst)...); err != nil {
			return nil, nil, err
		}
		o := ports.RenditionOut{Profile: p.key, Codec: p.codec, ObjectKey: prefix + p.key + "." + p.ext, ContentType: p.ct, DurationMS: a.DurationMS}
		if pr, err := w.probe(ctx, dst); err == nil {
			for _, s := range pr.Streams {
				if s.CodecType == "video" && s.Width > 0 {
					wv, hv := s.Width, s.Height
					o.Width, o.Height = &wv, &hv
					break
				}
			}
		}
		var err error
		if o.SHA256, err = sum(dst); err != nil {
			return nil, nil, err
		}
		if o.SizeBytes, err = w.Objects.UploadAsset(ctx, o.ObjectKey, p.ct, dst); err != nil {
			return nil, nil, err
		}
		outs = append(outs, o)
	}
	var poster *string
	if a.Kind == glint.KindVideo {
		dst := filepath.Join(dir, "poster.jpg")
		at := "1"
		if a.DurationMS != nil && *a.DurationMS < 2000 {
			at = "0"
		}
		if err := w.ffmpeg(ctx, "-ss", at, "-i", src, "-map_metadata", "-1", "-frames:v", "1", "-vf", "scale=-2:'min(720,ih)'", "-q:v", "4", dst); err != nil {
			return nil, nil, err
		}
		key := prefix + "poster.jpg"
		if _, err := w.Objects.UploadAsset(ctx, key, "image/jpeg", dst); err != nil {
			return nil, nil, err
		}
		poster = &key
	}
	return outs, poster, nil
}
