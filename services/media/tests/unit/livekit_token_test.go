package unit

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/devcldkai229/glitch/services/media/internal/adapters/outbound/livekit"
)

const (
	lkKey    = "devkey"
	lkSecret = "unit-test-placeholder-not-a-real-secret"
)

func lkSign(t *testing.T, method jwt.SigningMethod, key any, claims jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLiveKitVerify(t *testing.T) {
	c, err := livekit.New("http://127.0.0.1:1", lkKey, lkSecret)
	if err != nil {
		t.Fatal(err)
	}

	tok, err := c.Viewer("room-1", "user-1", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if id, room, err := c.Verify(tok); err != nil || id != "user-1" || room != "room-1" {
		t.Fatalf("own token: id=%q room=%q err=%v", id, room, err)
	}

	claims := func(edit func(jwt.MapClaims)) jwt.MapClaims {
		m := jwt.MapClaims{"iss": lkKey, "sub": "user-1", "exp": time.Now().Add(time.Hour).Unix(),
			"video": map[string]any{"roomJoin": true, "room": "room-1"}}
		if edit != nil {
			edit(m)
		}
		return m
	}
	hs := jwt.SigningMethodHS256
	if _, _, err := c.Verify(lkSign(t, hs, []byte(lkSecret), claims(nil))); err != nil {
		t.Fatalf("baseline claims must pass, or the cases below prove nothing: %v", err)
	}

	bad := map[string]string{
		"garbage":       "not-a-token",
		"wrong secret":  lkSign(t, hs, []byte("another-placeholder-secret-of-32-bytes!"), claims(nil)),
		"foreign key":   lkSign(t, hs, []byte(lkSecret), claims(func(m jwt.MapClaims) { m["iss"] = "other" })),
		"expired":       lkSign(t, hs, []byte(lkSecret), claims(func(m jwt.MapClaims) { m["exp"] = time.Now().Add(-time.Hour).Unix() })),
		"no expiry":     lkSign(t, hs, []byte(lkSecret), claims(func(m jwt.MapClaims) { delete(m, "exp") })),
		"unsigned":      lkSign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, claims(nil)),
		"no room grant": lkSign(t, hs, []byte(lkSecret), claims(func(m jwt.MapClaims) { delete(m, "video") })),
		"room admin": lkSign(t, hs, []byte(lkSecret), claims(func(m jwt.MapClaims) {
			m["video"] = map[string]any{"roomJoin": true, "room": "room-1", "roomAdmin": true}
		})),
	}
	for name, tok := range bad {
		if id, room, err := c.Verify(tok); err == nil {
			t.Errorf("%s: accepted as %q in %q", name, id, room)
		}
	}
}
