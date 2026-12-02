package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/publishing/internal/application/transcode"
	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
)

func TestSniffDecidesFromBytes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		head []byte
		kind string
		ok   bool
	}{
		{"png", []byte("\x89PNG\r\n\x1a\n0000000000"), glint.KindImage, true},
		{"jpeg", []byte("\xff\xd8\xff\xe0000000000000"), glint.KindImage, true},
		{"mp4", []byte("\x00\x00\x00\x18ftypisom0000"), glint.KindVideo, true},
		{"m4a", []byte("\x00\x00\x00\x18ftypM4A 0000"), glint.KindAudio, true},
		{"svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), "", false},
		{"html", []byte("<!DOCTYPE html><html><body>x</body></html>"), "", false},
		{"zip", []byte("PK\x03\x04000000000000"), "", false},
	}
	for _, c := range cases {
		kind, _, ok := transcode.Sniff(c.head)
		if ok != c.ok || kind != c.kind {
			t.Errorf("%s: got (%q, %v), want (%q, %v)", c.name, kind, ok, c.kind, c.ok)
		}
	}
}
