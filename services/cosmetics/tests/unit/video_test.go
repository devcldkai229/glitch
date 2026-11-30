package unit_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/devcldkai229/glitch/services/cosmetics/internal/adapters/outbound/ffmpeg"
	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
)

// TestVideoRules: only a transparent VP8/VP9 WebM within the limits is a gift;
// the stored size keeps the aspect with an even long side of at most 960.
func TestVideoRules(t *testing.T) {
	t.Parallel()
	ok := domain.VideoProbe{Codec: "vp9", Width: 1080, Height: 1920, FPS: 30, DurationMs: 9969, Alpha: true, HasAudio: true}
	if err := domain.ValidateVideo(ok); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]domain.VideoProbe{
		"no alpha":  {Codec: "vp9", Width: 1080, Height: 1920, FPS: 30, DurationMs: 5000},
		"h264":      {Codec: "h264", Width: 1080, Height: 1920, FPS: 30, DurationMs: 5000, Alpha: true},
		"too long":  {Codec: "vp9", Width: 1080, Height: 1920, FPS: 30, DurationMs: 16000, Alpha: true},
		"too big":   {Codec: "vp9", Width: 8000, Height: 1920, FPS: 30, DurationMs: 5000, Alpha: true},
		"too fast":  {Codec: "vp9", Width: 1080, Height: 1920, FPS: 120, DurationMs: 5000, Alpha: true},
		"no length": {Codec: "vp8", Width: 1080, Height: 1920, FPS: 30, Alpha: true},
	} {
		if err := domain.ValidateVideo(p); !errors.Is(err, domain.ErrInvalidVideo) {
			t.Errorf("%s accepted: %v", name, err)
		}
	}
	for _, c := range []struct{ w, h, ew, eh int }{{1080, 1920, 540, 960}, {1920, 1080, 960, 540}, {401, 301, 400, 300}} {
		if w, h := domain.VideoSize(c.w, c.h); w != c.ew || h != c.eh {
			t.Errorf("size %dx%d -> %dx%d, want %dx%d", c.w, c.h, w, h, c.ew, c.eh)
		}
	}
	if !domain.IsVideoKey("video/01a22aca-e4b5-7637-94be-4f65c488e5e0") || domain.IsVideoKey("svga/01a22aca-e4b5-7637-94be-4f65c488e5e0") ||
		domain.AnimationFormat("video/01a22aca-e4b5-7637-94be-4f65c488e5e0") != "VIDEO" {
		t.Error("video keys")
	}
	if err := (domain.RenderSpec{Asset: "video/01a22aca-e4b5-7637-94be-4f65c488e5e0"}).Validate(); err != nil {
		t.Errorf("a gift may draw a video: %v", err)
	}
}

// TestVideoTranscode runs the real ffmpeg on a generated transparent WebM: a
// smaller WebM, a stacked MP4 (twice the height) and a PNG poster come out; an
// opaque video is refused. Skips without ffmpeg.
func TestVideoTranscode(t *testing.T) {
	tc := ffmpeg.New("", "")
	if !tc.Available() {
		t.Skip("ffmpeg / ffprobe not on PATH")
	}
	dir := t.TempDir()
	mk := func(name, pix string) []byte {
		out := filepath.Join(dir, name)
		cmd := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=red@0.5:s=1080x1920:r=30:d=1,format="+pix,
			"-f", "lavfi", "-i", "sine=frequency=440:duration=1", "-c:v", "libvpx-vp9", "-pix_fmt", pix, "-b:v", "300k",
			"-auto-alt-ref", "0", "-c:a", "libopus", "-shortest", out)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("make %s: %v %s", name, err, b)
		}
		raw, _ := os.ReadFile(out)
		return raw
	}
	res, err := tc.Transcode(context.Background(), mk("alpha.webm", "yuva420p"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 540 || res.Height != 960 || !res.HasAudio || res.DurationMs < 900 || len(res.WebM) == 0 || len(res.MP4) == 0 {
		t.Fatalf("result: %dx%d audio=%v %d ms webm=%d mp4=%d", res.Width, res.Height, res.HasAudio, res.DurationMs, len(res.WebM), len(res.MP4))
	}
	if !bytes.HasPrefix(res.Poster, []byte("\x89PNG")) {
		t.Fatal("poster is a PNG")
	}
	mp4 := filepath.Join(dir, "stacked.mp4")
	_ = os.WriteFile(mp4, res.MP4, 0o600)
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "csv=p=0", mp4).Output()
	if err != nil || string(bytes.TrimSpace(out)) != "540,1920" {
		t.Fatalf("stacked mp4 is colour over alpha (540x1920): %q %v", out, err)
	}
	if _, err := tc.Transcode(context.Background(), mk("opaque.webm", "yuv420p")); !errors.Is(err, domain.ErrInvalidVideo) {
		t.Fatalf("an opaque video is refused: %v", err)
	}
}

// TestGiftBanner: a LEGENDARY gift's banner sits inside the player and its
// running line inside the banner; the artwork is an uploaded animation.
func TestGiftBanner(t *testing.T) {
	t.Parallel()
	ok := domain.Banner{Box: [4]float64{0.03, 0.02, 0.94, 0.12}, Text: [4]float64{0.15, 0.3, 0.7, 0.4}, Font: 1.2}
	if err := (domain.RenderSpec{Asset: "pvfx/fire/phoenix-burst", Banner: &ok}).Validate(); err != nil {
		t.Fatalf("valid banner: %v", err)
	}
	withArt := ok
	withArt.Asset = "svga/01a22aca-e4b5-7637-94be-4f65c488e5e0"
	if err := withArt.Validate(); err != nil {
		t.Fatalf("SVGA artwork: %v", err)
	}
	for name, b := range map[string]domain.Banner{
		"outside right": {Box: [4]float64{0.5, 0, 0.6, 0.1}, Text: ok.Text},
		"too small":     {Box: [4]float64{0, 0, 0.01, 0.1}, Text: ok.Text},
		"text outside":  {Box: ok.Box, Text: [4]float64{0.5, 0.5, 0.6, 0.6}},
		"font":          {Box: ok.Box, Text: ok.Text, Font: 3},
		"url asset":     {Asset: "https://example.com/x.svga", Box: ok.Box, Text: ok.Text},
		"sprite asset":  {Asset: "pvfx/fire/phoenix-burst", Box: ok.Box, Text: ok.Text},
	} {
		if err := b.Validate(); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}
