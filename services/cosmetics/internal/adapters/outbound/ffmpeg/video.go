// Package ffmpeg turns a designer's transparent WebM into the files Live
// gifts play: a smaller VP9+alpha WebM, a "stacked" H.264 MP4 (colour above,
// alpha below, for players without WebM alpha such as Safari / iOS) and a
// poster PNG. It runs the local ffmpeg / ffprobe binaries on a temp folder.
package ffmpeg

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
)

// Transcoder implements ports.VideoTranscoder.
type Transcoder struct {
	FFmpeg, FFprobe string
	Timeout         time.Duration
}

// New uses the given binaries ("ffmpeg" / "ffprobe" from PATH by default).
func New(ffmpeg, ffprobe string) *Transcoder {
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	if ffprobe == "" {
		ffprobe = "ffprobe"
	}
	return &Transcoder{FFmpeg: ffmpeg, FFprobe: ffprobe, Timeout: 3 * time.Minute}
}

// Available reports whether both binaries run.
func (t *Transcoder) Available() bool {
	return exec.Command(t.FFmpeg, "-version").Run() == nil && exec.Command(t.FFprobe, "-version").Run() == nil
}

// Transcode probes src, refuses what domain.ValidateVideo refuses, and makes the variants.
func (t *Transcoder) Transcode(ctx context.Context, src []byte) (ports.VideoResult, error) {
	ctx, cancel := context.WithTimeout(ctx, t.Timeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "glitch-video-")
	if err != nil {
		return ports.VideoResult{}, err
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "in.webm")
	if err := os.WriteFile(in, src, 0o600); err != nil {
		return ports.VideoResult{}, err
	}
	probe, err := t.probe(ctx, in)
	if err != nil {
		return ports.VideoResult{}, err
	}
	if err := domain.ValidateVideo(probe); err != nil {
		return ports.VideoResult{}, err
	}
	w, h := domain.VideoSize(probe.Width, probe.Height)
	scale := fmt.Sprintf("scale=%d:%d:flags=lanczos", w, h)
	// libvpx decoders keep the alpha plane (ffmpeg's native VP9 decoder drops it).
	dec := "libvpx-vp9"
	if strings.EqualFold(probe.Codec, "vp8") {
		dec = "libvpx"
	}
	webm, mp4, poster := filepath.Join(dir, "out.webm"), filepath.Join(dir, "out.mp4"), filepath.Join(dir, "poster.png")
	audioWebm := []string{"-an"}
	audioMP4 := []string{"-an"}
	if probe.HasAudio {
		audioWebm = []string{"-c:a", "libopus", "-b:a", "96k"}
		audioMP4 = []string{"-c:a", "aac", "-b:a", "128k"}
	}
	// 1) VP9 with alpha, 540x960 class.
	args := append([]string{"-y", "-hide_banner", "-loglevel", "error", "-c:v", dec, "-i", in, "-vf", scale + ",format=yuva420p",
		// Constrained quality: ~2.3 Mbit/s with the alpha plane (a 10 s 9:16 gift is ~3 MB).
		"-c:v", "libvpx-vp9", "-pix_fmt", "yuva420p", "-b:v", "1200k", "-maxrate", "1600k", "-minrate", "400k", "-crf", "36",
		"-deadline", "good", "-cpu-used", "4", "-row-mt", "1",
		"-auto-alt-ref", "0"}, audioWebm...)
	if err := t.run(ctx, append(args, webm)...); err != nil {
		return ports.VideoResult{}, err
	}
	// 2) Stacked MP4: colour on top, the alpha plane as grey below (2x height).
	filter := fmt.Sprintf("[0:v]%s,format=yuva420p,split=2[c][a];[c]format=yuv420p[colour];[a]alphaextract,format=yuv420p[alpha];[colour][alpha]vstack[out]", scale)
	args = append([]string{"-y", "-hide_banner", "-loglevel", "error", "-c:v", dec, "-i", in, "-filter_complex", filter,
		"-map", "[out]", "-map", "0:a?", "-c:v", "libx264", "-preset", "veryfast", "-crf", "26", "-maxrate", "2500k", "-bufsize", "5000k", "-pix_fmt", "yuv420p",
		"-profile:v", "main", "-movflags", "+faststart"}, audioMP4...)
	if err := t.run(ctx, append(args, mp4)...); err != nil {
		return ports.VideoResult{}, err
	}
	// 3) Poster: a frame 40% in (openings are often empty), with alpha.
	at := strconv.FormatFloat(float64(probe.DurationMs)*0.4/1000, 'f', 2, 64)
	if err := t.run(ctx, "-y", "-hide_banner", "-loglevel", "error", "-c:v", dec, "-ss", at, "-i", in, "-frames:v", "1",
		"-vf", scale+",format=rgba", poster); err != nil {
		return ports.VideoResult{}, err
	}
	out := ports.VideoResult{Width: w, Height: h, FPS: int(probe.FPS + 0.5), DurationMs: probe.DurationMs, HasAudio: probe.HasAudio}
	out.Frames = max(1, probe.DurationMs*out.FPS/1000)
	if out.WebM, err = os.ReadFile(webm); err != nil {
		return ports.VideoResult{}, err
	}
	if out.MP4, err = os.ReadFile(mp4); err != nil {
		return ports.VideoResult{}, err
	}
	if out.Poster, err = os.ReadFile(poster); err != nil {
		return ports.VideoResult{}, err
	}
	return out, nil
}

func (t *Transcoder) run(ctx context.Context, args ...string) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, t.FFmpeg, args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return fmt.Errorf("ffmpeg: %v %s", err, msg)
	}
	return nil
}

func (t *Transcoder) probe(ctx context.Context, path string) (domain.VideoProbe, error) {
	out, err := exec.CommandContext(ctx, t.FFprobe, "-v", "error", "-show_entries",
		"format=duration:stream=codec_type,codec_name,width,height,avg_frame_rate,pix_fmt:stream_tags=alpha_mode", "-of", "json", path).Output()
	if err != nil {
		return domain.VideoProbe{}, fmt.Errorf("%w: the file is not a readable video", domain.ErrInvalidVideo)
	}
	var j struct {
		Streams []struct {
			CodecType    string            `json:"codec_type"`
			CodecName    string            `json:"codec_name"`
			Width        int               `json:"width"`
			Height       int               `json:"height"`
			AvgFrameRate string            `json:"avg_frame_rate"`
			PixFmt       string            `json:"pix_fmt"`
			Tags         map[string]string `json:"tags"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &j); err != nil {
		return domain.VideoProbe{}, fmt.Errorf("%w: the file is not a readable video", domain.ErrInvalidVideo)
	}
	var p domain.VideoProbe
	for _, s := range j.Streams {
		switch s.CodecType {
		case "video":
			if p.Codec != "" {
				continue
			}
			p.Codec, p.Width, p.Height = s.CodecName, s.Width, s.Height
			p.FPS = rate(s.AvgFrameRate)
			// WebM marks alpha with the ALPHA_MODE tag; ffprobe's native decoder reports yuv420p.
			p.Alpha = s.Tags["alpha_mode"] == "1" || s.Tags["ALPHA_MODE"] == "1" || strings.HasPrefix(s.PixFmt, "yuva")
		case "audio":
			p.HasAudio = true
		}
	}
	if d, err := strconv.ParseFloat(j.Format.Duration, 64); err == nil {
		p.DurationMs = int(d * 1000)
	}
	return p, nil
}

func rate(s string) float64 {
	n, d, ok := strings.Cut(s, "/")
	a, err1 := strconv.ParseFloat(n, 64)
	if !ok {
		return a
	}
	b, err2 := strconv.ParseFloat(d, 64)
	if err1 != nil || err2 != nil || b == 0 {
		return 0
	}
	return a / b
}
