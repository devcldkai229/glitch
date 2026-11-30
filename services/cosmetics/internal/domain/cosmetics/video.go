package cosmetics

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Transparent video gift effects (render key "video/<uuid>"): an uploaded
// WebM whose VP8/VP9 stream carries an alpha channel.
const (
	MaxVideoUploadBytes = 48 << 20 // the designer's original
	MaxVideoSeconds     = 15
	MaxVideoSide        = 4096
	// Stored size: the long side is scaled down to this (540x960 for 9:16).
	VideoLongSide = 960
	// VideoEncoder names the current encoding settings; a video stored with
	// older ones is re-encoded when its file is uploaded again.
	VideoEncoder = "vp9cq36-h264crf26"
)

var videoKey = regexp.MustCompile(`^video/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// IsVideoKey reports a render key that names an uploaded transparent video.
func IsVideoKey(k string) bool { return videoKey.MatchString(k) }

// IsAnimationKey reports an uploaded Live gift movie: SVGA or video.
func IsAnimationKey(k string) bool { return IsSVGAKey(k) || IsVideoKey(k) }

// AnimationFormat is the stored format a render key names ("" if neither).
func AnimationFormat(k string) string {
	switch {
	case IsSVGAKey(k):
		return "SVGA"
	case IsVideoKey(k):
		return "VIDEO"
	}
	return ""
}

// VideoProbe is what ffprobe says about an upload.
type VideoProbe struct {
	Codec      string
	Width      int
	Height     int
	FPS        float64
	DurationMs int
	Alpha      bool
	HasAudio   bool
}

// ErrInvalidVideo is returned by ValidateVideo.
var ErrInvalidVideo = errors.New("cosmetics: invalid video")

// ValidateVideo accepts a WebM VP8/VP9 with alpha, at most MaxVideoSeconds
// long and MaxVideoSide on a side.
func ValidateVideo(p VideoProbe) error {
	bad := func(f string, a ...any) error { return fmt.Errorf("%w: "+f, append([]any{ErrInvalidVideo}, a...)...) }
	switch strings.ToLower(p.Codec) {
	case "vp8", "vp9":
	default:
		return bad("the video must be WebM VP8/VP9 (got %q)", p.Codec)
	}
	if !p.Alpha {
		return bad("the video has no transparency (alpha channel); export it with a transparent background")
	}
	if p.Width < 16 || p.Height < 16 || p.Width > MaxVideoSide || p.Height > MaxVideoSide {
		return bad("the video must be 16..%d px on each side", MaxVideoSide)
	}
	if p.DurationMs <= 0 || p.DurationMs > MaxVideoSeconds*1000 {
		return bad("the video must last at most %d s", MaxVideoSeconds)
	}
	if p.FPS <= 0 || p.FPS > 60 {
		return bad("the video must be at most 60 frames per second")
	}
	return nil
}

// VideoSize is the stored size for a source of w x h: the long side becomes
// VideoLongSide (never upscaled), both sides even.
func VideoSize(w, h int) (int, int) {
	long := max(w, h)
	if long <= VideoLongSide {
		return w &^ 1, h &^ 1
	}
	if w >= h {
		return VideoLongSide, (h * VideoLongSide / w) &^ 1
	}
	return (w * VideoLongSide / h) &^ 1, VideoLongSide
}
