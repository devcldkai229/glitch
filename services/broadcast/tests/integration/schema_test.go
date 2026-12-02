package integration_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// TestBroadcastSchemaInvariants checks the constraints Broadcast Control
// relies on (GL-ADR-040): scope/audience per origin, one active broadcast
// per host, unique stream keys and one output per generation and profile.
func TestBroadcastSchemaInvariants(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	host := id()
	insert := func(state, audience, key string) (uuid.UUID, error) {
		b := id()
		_, err := pool.Exec(ctx, `INSERT INTO broadcast.broadcasts (id, host_user_id, origin_type, title, audience, state, stream_key)
			VALUES ($1, $2, 'PERSONAL', 'Hello', $3, $4, $5)`, b, host, audience, state, key)
		return b, err
	}
	expectErr := func(err error, frag string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), frag) {
			t.Fatalf("want error containing %q, got %v", frag, err)
		}
	}
	live, err := insert("LIVE", "PUBLIC", "k1")
	if err != nil {
		t.Fatal(err)
	}
	_, err = insert("STARTING", "PUBLIC", "k2")
	expectErr(err, "uq_broadcasts_host_active")
	if _, err := insert("ENDED", "PUBLIC", "k3"); err != nil {
		t.Fatalf("ended history row: %v", err)
	}
	_, err = insert("DRAFT", "PUBLIC", "k1")
	expectErr(err, "uq_broadcasts_stream_key")
	_, err = insert("DRAFT", "CHANNEL", "k4")
	expectErr(err, "chk_broadcasts_audience")

	out := func(gen int) error {
		_, err := pool.Exec(ctx, `INSERT INTO broadcast.broadcast_outputs (id, broadcast_id, generation, provider, profile_key, state)
			VALUES ($1, $2, $3, 'LIVEKIT_EGRESS', 'hls', 'REQUESTED')`, id(), live, gen)
		return err
	}
	if err := out(1); err != nil {
		t.Fatal(err)
	}
	expectErr(out(1), "uq_broadcast_outputs")
	if err := out(2); err != nil {
		t.Fatalf("next generation: %v", err)
	}
}
