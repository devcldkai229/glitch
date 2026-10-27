package invite_test

import (
	"bytes"
	"testing"

	"github.com/devcldkai229/glitch/services/community/internal/domain/invite"
)

func TestGenerateCodeHashRoundTrip(t *testing.T) {
	t.Parallel()
	raw, hash, prefix, err := invite.GenerateCode()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 4 {
		t.Fatalf("raw too short: %q", raw)
	}
	if len(prefix) != 4 || prefix != raw[:4] {
		t.Fatalf("prefix=%q raw=%q", prefix, raw)
	}
	if len(hash) != 32 {
		t.Fatalf("hash len=%d", len(hash))
	}
	if !bytes.Equal(invite.HashCode(raw), hash) {
		t.Fatal("HashCode mismatch")
	}
	// Second generate must differ almost always.
	raw2, hash2, _, err := invite.GenerateCode()
	if err != nil {
		t.Fatal(err)
	}
	if raw == raw2 || bytes.Equal(hash, hash2) {
		t.Fatal("expected distinct codes")
	}
}
