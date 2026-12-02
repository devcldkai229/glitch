package cosmetics

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"
)

// SVGA animations (owner request 2026-11-30): the SVGA 2.x format used by
// live-streaming gift effects — a zlib-compressed protobuf MovieEntity with
// its PNG frames (and optional audio) embedded. Cosmetics stores and checks
// the file; the web plays it with the `svga` player. Only Live gift effects
// may use one (render.asset = "svga/<uuid>").

// SVGA limits.
const (
	MaxSVGABytes    = 16 << 20 // upload
	MaxSVGAInflated = 64 << 20 // after zlib (zip-bomb guard)
	MaxSVGASide     = 4096
	MaxSVGAFPS      = 60
	MaxSVGAFrames   = 3600
	MaxSVGAImages   = 2000
)

// ErrInvalidSVGA is returned for anything that is not a playable SVGA 2.x file.
var ErrInvalidSVGA = errors.New("cosmetics: invalid SVGA")

var svgaKey = regexp.MustCompile(`^svga/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// IsSVGAKey reports a render key that names an uploaded SVGA animation.
func IsSVGAKey(k string) bool { return svgaKey.MatchString(k) }

// SVGAInfo is what the checker learned from a file.
type SVGAInfo struct {
	Version       string
	Width, Height int
	FPS, Frames   int
	Images        int
	Sprites       int
	Audios        int
}

// DurationMs is the clip length.
func (i SVGAInfo) DurationMs() int {
	if i.FPS <= 0 {
		return 0
	}
	return i.Frames * 1000 / i.FPS
}

func svgaErr(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidSVGA}, a...)...)
}

var pngMagic = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// isAudio recognises the MP3 payloads SVGA 2 keeps next to its images.
func isAudio(b []byte) bool {
	return bytes.HasPrefix(b, []byte("ID3")) || (len(b) > 1 && b[0] == 0xFF && b[1]&0xE0 == 0xE0)
}

// ParseSVGA inflates and checks an SVGA 2.x file without trusting any length
// it declares: every field is bounds-checked against the inflated buffer.
func ParseSVGA(raw []byte) (SVGAInfo, error) {
	if len(raw) == 0 || len(raw) > MaxSVGABytes {
		return SVGAInfo{}, svgaErr("the file must be 1 byte to 16 MB")
	}
	if bytes.HasPrefix(raw, []byte("PK")) {
		return SVGAInfo{}, svgaErr("SVGA 1.x (zip) is not supported; export SVGA 2.x")
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return SVGAInfo{}, svgaErr("not an SVGA 2.x file (zlib)")
	}
	defer zr.Close()
	body, err := io.ReadAll(io.LimitReader(zr, MaxSVGAInflated+1))
	if err != nil {
		return SVGAInfo{}, svgaErr("corrupt data")
	}
	if len(body) > MaxSVGAInflated {
		return SVGAInfo{}, svgaErr("too large once unpacked")
	}
	var info SVGAInfo
	audioKeys := 0
	err = walk(body, func(field int, wire int, v []byte, n uint64) error {
		switch {
		case field == 1 && wire == 2:
			info.Version = string(v)
		case field == 2 && wire == 2:
			return walk(v, func(f, w int, pv []byte, pn uint64) error {
				switch {
				case f == 1 && w == 5:
					info.Width = int(math.Round(float64(math.Float32frombits(uint32(pn)))))
				case f == 2 && w == 5:
					info.Height = int(math.Round(float64(math.Float32frombits(uint32(pn)))))
				case f == 3 && w == 0:
					info.FPS = int(pn)
				case f == 4 && w == 0:
					info.Frames = int(pn)
				}
				return nil
			})
		case field == 3 && wire == 2:
			info.Images++
			if info.Images > MaxSVGAImages {
				return svgaErr("too many images")
			}
			var val []byte
			if err := walk(v, func(f, w int, ev []byte, _ uint64) error {
				if f == 2 && w == 2 {
					val = ev
				}
				return nil
			}); err != nil {
				return err
			}
			switch {
			case bytes.HasPrefix(val, pngMagic):
			case isAudio(val):
				audioKeys++
			default:
				return svgaErr("embedded images must be PNG")
			}
		case field == 4 && wire == 2:
			info.Sprites++
		case field == 5 && wire == 2:
			info.Audios++
		}
		return nil
	})
	if err != nil {
		return SVGAInfo{}, err
	}
	switch {
	case !strings.HasPrefix(info.Version, "2."):
		return SVGAInfo{}, svgaErr("unsupported version %q", info.Version)
	case info.Width < 1 || info.Height < 1 || info.Width > MaxSVGASide || info.Height > MaxSVGASide:
		return SVGAInfo{}, svgaErr("canvas must be 1..%d px", MaxSVGASide)
	case info.FPS < 1 || info.FPS > MaxSVGAFPS:
		return SVGAInfo{}, svgaErr("fps must be 1..%d", MaxSVGAFPS)
	case info.Frames < 1 || info.Frames > MaxSVGAFrames:
		return SVGAInfo{}, svgaErr("frames must be 1..%d", MaxSVGAFrames)
	case info.Images-audioKeys < 1 || info.Sprites < 1:
		return SVGAInfo{}, svgaErr("nothing to draw")
	}
	return info, nil
}

// walk iterates the top-level fields of one protobuf message. Length-delimited
// values are sub-slices of buf (no copies); fixed values come back in n.
func walk(buf []byte, fn func(field, wire int, v []byte, n uint64) error) error {
	for i := 0; i < len(buf); {
		key, k := binary.Uvarint(buf[i:])
		if k <= 0 {
			return svgaErr("corrupt message")
		}
		i += k
		field, wire := int(key>>3), int(key&7)
		if field == 0 {
			return svgaErr("corrupt message")
		}
		switch wire {
		case 0:
			v, k := binary.Uvarint(buf[i:])
			if k <= 0 {
				return svgaErr("corrupt varint")
			}
			i += k
			if err := fn(field, wire, nil, v); err != nil {
				return err
			}
		case 1:
			if i+8 > len(buf) {
				return svgaErr("truncated")
			}
			if err := fn(field, wire, nil, binary.LittleEndian.Uint64(buf[i:])); err != nil {
				return err
			}
			i += 8
		case 2:
			l, k := binary.Uvarint(buf[i:])
			if k <= 0 || l > uint64(len(buf)-i-k) {
				return svgaErr("truncated")
			}
			i += k
			if err := fn(field, wire, buf[i:i+int(l)], 0); err != nil {
				return err
			}
			i += int(l)
		case 5:
			if i+4 > len(buf) {
				return svgaErr("truncated")
			}
			if err := fn(field, wire, nil, uint64(binary.LittleEndian.Uint32(buf[i:]))); err != nil {
				return err
			}
			i += 4
		default:
			return svgaErr("unsupported field encoding")
		}
	}
	return nil
}

// SanitizeSVGA returns a playable copy of an SVGA 2.x file for the web
// player: embedded audio (MP3 entries in the image map, and the audio list)
// is dropped — the player draws frames only and would try to decode the MP3
// bytes as images. Every other field is copied byte for byte, then the movie
// is re-compressed. The result passes ParseSVGA.
func SanitizeSVGA(raw []byte) ([]byte, SVGAInfo, error) {
	info, err := ParseSVGA(raw)
	if err != nil {
		return nil, SVGAInfo{}, err
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, SVGAInfo{}, svgaErr("not an SVGA 2.x file (zlib)")
	}
	body, err := io.ReadAll(io.LimitReader(zr, MaxSVGAInflated+1))
	_ = zr.Close()
	if err != nil || len(body) > MaxSVGAInflated {
		return nil, SVGAInfo{}, svgaErr("corrupt data")
	}
	out := make([]byte, 0, len(body))
	for i := 0; i < len(body); {
		start := i
		key, k := binary.Uvarint(body[i:])
		if k <= 0 {
			return nil, SVGAInfo{}, svgaErr("corrupt message")
		}
		i += k
		field, wire := int(key>>3), int(key&7)
		var val []byte
		switch wire {
		case 0:
			_, k := binary.Uvarint(body[i:])
			if k <= 0 {
				return nil, SVGAInfo{}, svgaErr("corrupt varint")
			}
			i += k
		case 1:
			i += 8
		case 5:
			i += 4
		case 2:
			l, k := binary.Uvarint(body[i:])
			if k <= 0 || l > uint64(len(body)-i-k) {
				return nil, SVGAInfo{}, svgaErr("truncated")
			}
			val = body[i+k : i+k+int(l)]
			i += k + int(l)
		default:
			return nil, SVGAInfo{}, svgaErr("unsupported field encoding")
		}
		if i > len(body) {
			return nil, SVGAInfo{}, svgaErr("truncated")
		}
		if field == 5 { // audio list
			continue
		}
		if field == 3 && wire == 2 { // image map entry: drop audio payloads
			var v []byte
			_ = walk(val, func(f, w int, ev []byte, _ uint64) error {
				if f == 2 && w == 2 {
					v = ev
				}
				return nil
			})
			if isAudio(v) {
				continue
			}
		}
		out = append(out, body[start:i]...)
	}
	var z bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&z, zlib.BestCompression)
	if _, err := zw.Write(out); err != nil {
		return nil, SVGAInfo{}, err
	}
	if err := zw.Close(); err != nil {
		return nil, SVGAInfo{}, err
	}
	clean, err := ParseSVGA(z.Bytes())
	if err != nil {
		return nil, SVGAInfo{}, err
	}
	clean.Audios = info.Audios // what the original carried (dropped here)
	return z.Bytes(), clean, nil
}
