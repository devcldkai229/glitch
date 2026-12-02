// Package snapshot grabs one frame of a live stream with ffmpeg (Live
// Discovery thumbnails, GL-ADR-044). It reads the same grant-checked HLS the
// watcher probes, so a thumbnail never bypasses the origin's admission.
package snapshot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
	"time"
)

// MaxJPEG bounds one thumbnail (the table's CHECK allows 256 KiB).
const MaxJPEG = 200 << 10

// FFmpeg runs `ffmpeg` (Path) against EdgeURL with the HLS Host header.
type FFmpeg struct {
	Path    string
	EdgeURL string
	Host    string
	// Width of the JPEG in pixels (height follows the stream's aspect).
	Width   int
	Timeout time.Duration
}

// New fills defaults: ffmpeg on PATH, http://127.0.0.1 + hls.localhost, 480 px, 12 s.
func New(path, edge, host string) *FFmpeg {
	if path == "" {
		path = "ffmpeg"
	}
	if edge == "" {
		edge = "http://127.0.0.1"
	}
	if host == "" {
		host = "hls.localhost"
	}
	return &FFmpeg{Path: path, EdgeURL: strings.TrimRight(edge, "/"), Host: host, Width: 480, Timeout: 12 * time.Second}
}

// Available reports whether the ffmpeg binary can be found.
func (f *FFmpeg) Available() bool {
	_, err := exec.LookPath(f.Path)
	return err == nil
}

// Frame grabs one JPEG. The stream key and grant are server-made values,
// passed as one URL argument (no shell).
func (f *FFmpeg) Frame(ctx context.Context, streamKey, grant string) ([]byte, error) {
	if streamKey == "" || strings.ContainsAny(streamKey, `/?#\ `) {
		return nil, errors.New("snapshot: bad stream key")
	}
	ctx, cancel := context.WithTimeout(ctx, f.Timeout)
	defer cancel()
	src := f.EdgeURL + "/live/" + streamKey + "/index.m3u8?grant=" + url.QueryEscape(grant)
	cmd := exec.CommandContext(ctx, f.Path, "-hide_banner", "-loglevel", "error", "-nostdin",
		"-headers", "Host: "+f.Host+"\r\n",
		"-i", src, "-frames:v", "1", "-vf", fmt.Sprintf("scale=%d:-2", f.Width), "-q:v", "6", "-f", "image2", "-c:v", "mjpeg", "pipe:1")
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, fmt.Errorf("snapshot: ffmpeg: %w: %s", err, msg)
	}
	b := out.Bytes()
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return nil, errors.New("snapshot: not a JPEG")
	}
	if len(b) > MaxJPEG {
		return nil, errors.New("snapshot: JPEG too large")
	}
	return b, nil
}
