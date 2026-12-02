package cosmetics

import (
	"bytes"
	"compress/zlib"
	"io"
)

// SVGAAudio is one sound of an SVGA movie, pulled out so the web can play it
// next to the frames (the frame player has no audio).
type SVGAAudio struct {
	Key        string
	StartFrame int
	EndFrame   int
	// OffsetMs: where playback starts inside the audio file.
	OffsetMs int
	Data     []byte
}

// SVGA audio limits.
const (
	MaxSVGAAudios     = 8
	MaxSVGAAudioBytes = 4 << 20
)

// ExtractSVGAAudio returns the movie's sounds (MP3 payloads from the image
// map, timed by the audio list), in list order. A file without audio returns nil.
func ExtractSVGAAudio(raw []byte) ([]SVGAAudio, error) {
	if _, err := ParseSVGA(raw); err != nil {
		return nil, err
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, svgaErr("not an SVGA 2.x file (zlib)")
	}
	body, err := io.ReadAll(io.LimitReader(zr, MaxSVGAInflated+1))
	_ = zr.Close()
	if err != nil || len(body) > MaxSVGAInflated {
		return nil, svgaErr("corrupt data")
	}
	payload := map[string][]byte{}
	var list []SVGAAudio
	err = walk(body, func(field, wire int, v []byte, _ uint64) error {
		switch {
		case field == 3 && wire == 2:
			var name string
			var val []byte
			_ = walk(v, func(f, w int, ev []byte, _ uint64) error {
				if f == 1 && w == 2 {
					name = string(ev)
				} else if f == 2 && w == 2 {
					val = ev
				}
				return nil
			})
			if isAudio(val) {
				payload[name] = val
			}
		case field == 5 && wire == 2:
			var a SVGAAudio
			if err := walk(v, func(f, w int, ev []byte, n uint64) error {
				switch {
				case f == 1 && w == 2:
					a.Key = string(ev)
				case f == 2 && w == 0:
					a.StartFrame = int(n)
				case f == 3 && w == 0:
					a.EndFrame = int(n)
				case f == 4 && w == 0:
					a.OffsetMs = int(n)
				}
				return nil
			}); err != nil {
				return err
			}
			list = append(list, a)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var out []SVGAAudio
	for _, a := range list {
		data, ok := payload[a.Key]
		if !ok {
			continue // listed but not embedded: nothing to play
		}
		if len(out) == MaxSVGAAudios {
			return nil, svgaErr("too many sounds")
		}
		if len(data) > MaxSVGAAudioBytes {
			return nil, svgaErr("a sound is larger than 4 MB")
		}
		a.Data = data
		out = append(out, a)
	}
	return out, nil
}
