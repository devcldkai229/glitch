package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/media/internal/domain/voice"
	"github.com/google/uuid"
)

func TestIdentityRoundTrip(t *testing.T) {
	t.Parallel()
	u := uuid.Must(uuid.NewV7())
	id := voice.Identity(u, 42)
	got, fence, err := voice.ParseIdentity(id)
	if err != nil || got != u || fence != 42 {
		t.Fatalf("round trip: %v %d %v", got, fence, err)
	}
	for _, bad := range []string{"", "u:", "u:x:f:1", "u:" + u.String(), "u:" + u.String() + ":f:0", "u:" + u.String() + ":f:-3", "x:" + u.String() + ":f:1"} {
		if _, _, err := voice.ParseIdentity(bad); err == nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
}

func TestLimitsAndRoomNames(t *testing.T) {
	t.Parallel()
	five := 5
	if voice.EffectiveLimit(nil) != 25 || voice.EffectiveLimit(&five) != 5 {
		t.Fatal("effective limit")
	}
	ch := uuid.Must(uuid.NewV7())
	if voice.RoomName(ch, 1) == voice.RoomName(ch, 2) {
		t.Fatal("generations must not share a room name")
	}
	if !voice.Active(voice.StateConnecting) || !voice.Active(voice.StateConnected) || voice.Active(voice.StateRevoked) {
		t.Fatal("active states")
	}
}
