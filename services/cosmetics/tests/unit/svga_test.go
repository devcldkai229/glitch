package unit_test

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"math"
	"testing"

	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
)

// Minimal protobuf writer for SVGA 2 MovieEntity fixtures.
func pbKey(field, wire int) []byte { return binary.AppendUvarint(nil, uint64(field<<3|wire)) }

func pbBytes(field int, v []byte) []byte {
	out := pbKey(field, 2)
	out = binary.AppendUvarint(out, uint64(len(v)))
	return append(out, v...)
}

func pbVarint(field int, v uint64) []byte { return binary.AppendUvarint(pbKey(field, 0), v) }

func pbFloat(field int, f float32) []byte {
	return binary.LittleEndian.AppendUint32(pbKey(field, 5), math.Float32bits(f))
}

// SVGAFixture builds a zlib-compressed SVGA 2 movie (exported for the integration test's copy).
func svgaFixture(version string, w, h float32, fps, frames int, image []byte) []byte {
	var params []byte
	params = append(params, pbFloat(1, w)...)
	params = append(params, pbFloat(2, h)...)
	params = append(params, pbVarint(3, uint64(fps))...)
	params = append(params, pbVarint(4, uint64(frames))...)
	entry := append(pbBytes(1, []byte("img_0")), pbBytes(2, image)...)
	sprite := pbBytes(1, []byte("img_0"))
	var movie []byte
	movie = append(movie, pbBytes(1, []byte(version))...)
	movie = append(movie, pbBytes(2, params)...)
	movie = append(movie, pbBytes(3, entry)...)
	movie = append(movie, pbBytes(4, sprite)...)
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	_, _ = zw.Write(movie)
	_ = zw.Close()
	return z.Bytes()
}

var pngStub = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}

func TestParseSVGA(t *testing.T) {
	t.Parallel()
	info, err := domain.ParseSVGA(svgaFixture("2.1.0", 750, 1624, 10, 80, pngStub))
	if err != nil || info.Width != 750 || info.Height != 1624 || info.FPS != 10 || info.Frames != 80 || info.DurationMs() != 8000 {
		t.Fatalf("valid movie: %+v %v", info, err)
	}
	// A bomb: 70 MB of zeros compresses to almost nothing.
	var bomb bytes.Buffer
	zw := zlib.NewWriter(&bomb)
	_, _ = zw.Write(make([]byte, 70<<20))
	_ = zw.Close()
	for name, raw := range map[string][]byte{
		"empty":       nil,
		"svga 1 zip":  []byte("PK\x03\x04rest"),
		"not zlib":    []byte("hello"),
		"bomb":        bomb.Bytes(),
		"version 1":   svgaFixture("1.5.0", 100, 100, 20, 10, pngStub),
		"no size":     svgaFixture("2.0.0", 0, 100, 20, 10, pngStub),
		"huge canvas": svgaFixture("2.0.0", 5000, 100, 20, 10, pngStub),
		"fps":         svgaFixture("2.0.0", 100, 100, 0, 10, pngStub),
		"frames":      svgaFixture("2.0.0", 100, 100, 20, 99999, pngStub),
		"not png":     svgaFixture("2.0.0", 100, 100, 20, 10, []byte("<svg onload=alert(1)>")),
	} {
		if _, err := domain.ParseSVGA(raw); !errors.Is(err, domain.ErrInvalidSVGA) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Embedded audio (an MP3 in the image map + the audio list) is dropped for the web player.
	mp3 := append([]byte("ID3"), make([]byte, 16)...)
	withAudio := svgaFixtureAudio(mp3)
	if info, err := domain.ParseSVGA(withAudio); err != nil || info.Audios != 1 || info.Images != 2 {
		t.Fatalf("movie with audio: %+v %v", info, err)
	}
	clean, info, err := domain.SanitizeSVGA(withAudio)
	if err != nil || info.Images != 1 || info.Width != 100 {
		t.Fatalf("sanitize: %+v %v", info, err)
	}
	if again, _ := domain.ParseSVGA(clean); again.Audios != 0 || again.Images != 1 {
		t.Fatalf("clean copy has no audio: %+v", again)
	}
	// Sounds are pulled out with their timing (the web plays them next to the frames).
	sounds, err := domain.ExtractSVGAAudio(withAudio)
	if err != nil || len(sounds) != 1 || sounds[0].Key != "snd_0" || len(sounds[0].Data) != len(mp3) {
		t.Fatalf("extract audio: %+v %v", sounds, err)
	}
	if none, err := domain.ExtractSVGAAudio(svgaFixture("2.1.0", 100, 100, 10, 10, pngStub)); err != nil || len(none) != 0 {
		t.Fatalf("no audio: %v %v", none, err)
	}
	// A designer box stretches an SVGA within bounds.
	for _, bad := range [][2]float64{{0.01, 0.5}, {0.5, 2}} {
		b := bad
		if err := (domain.RenderSpec{Asset: "svga/01a22aca-e4b5-7637-94be-4f65c488e5e0", Box: &b}).Validate(); err == nil {
			t.Errorf("box %v must be refused", bad)
		}
	}
	ok := [2]float64{0.4, 0.9}
	if err := (domain.RenderSpec{Asset: "svga/01a22aca-e4b5-7637-94be-4f65c488e5e0", Box: &ok}).Validate(); err != nil {
		t.Errorf("box: %v", err)
	}
	if !domain.IsSVGAKey("svga/01a22aca-e4b5-7637-94be-4f65c488e5e0") || domain.IsSVGAKey("svga/../etc") {
		t.Error("svga render keys are svga/<uuid> only")
	}
	// The main asset of a spec may be an SVGA; nothing else is accepted.
	if err := (domain.RenderSpec{Asset: "svga/01a22aca-e4b5-7637-94be-4f65c488e5e0"}).Validate(); err != nil {
		t.Errorf("svga main asset: %v", err)
	}
	if err := (domain.RenderSpec{Asset: "https://evil.example/x.svga"}).Validate(); err == nil {
		t.Error("a URL is never a render key")
	}
	if err := (domain.RenderSpec{Asset: "pvfx/ui/star-burst-pickup", Reveal: "sideways"}).Validate(); err == nil {
		t.Error("unknown reveal order")
	}
	if err := (domain.RenderSpec{Asset: "pvfx/ui/star-burst-pickup", Reveal: "effect_first"}).Validate(); err != nil {
		t.Errorf("reveal effect_first: %v", err)
	}
	// The main animation turns within one full circle either way.
	for _, deg := range []float64{-361, 361} {
		if err := (domain.RenderSpec{Asset: "pvfx/ui/star-burst-pickup", Rotate: deg}).Validate(); err == nil {
			t.Errorf("rotate %v must be refused", deg)
		}
	}
	if err := (domain.RenderSpec{Asset: "pvfx/ui/star-burst-pickup", Rotate: -42.5}).Validate(); err != nil {
		t.Errorf("rotate: %v", err)
	}
	// The designer's gap between the two parts stays within the intro.
	for _, ms := range []int{-1, domain.MaxRevealMs + 1} {
		if err := (domain.RenderSpec{Asset: "pvfx/ui/star-burst-pickup", Reveal: "effect_first", RevealMs: ms}).Validate(); err == nil {
			t.Errorf("reveal_ms %d must be refused", ms)
		}
	}
	if err := (domain.RenderSpec{Asset: "pvfx/ui/star-burst-pickup", Reveal: "avatar_first", RevealMs: 1200}).Validate(); err != nil {
		t.Errorf("reveal_ms 1200: %v", err)
	}
}

// svgaFixtureAudio: one PNG frame plus an MP3 entry and an audio list item.
func svgaFixtureAudio(mp3 []byte) []byte {
	var params []byte
	params = append(params, pbFloat(1, 100)...)
	params = append(params, pbFloat(2, 100)...)
	params = append(params, pbVarint(3, 20)...)
	params = append(params, pbVarint(4, 10)...)
	var movie []byte
	movie = append(movie, pbBytes(1, []byte("2.0.0"))...)
	movie = append(movie, pbBytes(2, params)...)
	movie = append(movie, pbBytes(3, append(pbBytes(1, []byte("img_0")), pbBytes(2, pngStub)...))...)
	movie = append(movie, pbBytes(3, append(pbBytes(1, []byte("snd_0")), pbBytes(2, mp3)...))...)
	movie = append(movie, pbBytes(4, pbBytes(1, []byte("img_0")))...)
	movie = append(movie, pbBytes(5, pbBytes(1, []byte("snd_0")))...)
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	_, _ = zw.Write(movie)
	_ = zw.Close()
	return z.Bytes()
}
