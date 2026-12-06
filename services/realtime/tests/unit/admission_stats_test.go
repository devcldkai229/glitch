package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	httpapi "github.com/devcldkai229/glitch/services/realtime/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/realtime/internal/admission"
	"github.com/devcldkai229/glitch/services/realtime/internal/protocol"
)

func TestAdmissionBucketRefills(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	b := admission.New(2)
	b.Now = func() time.Time { return now }
	for i := 0; i < 2; i++ {
		if ok, _ := b.Allow(); !ok {
			t.Fatalf("token %d of the burst refused", i)
		}
	}
	ok, wait := b.Allow()
	if ok || wait <= 0 || wait > 500*time.Millisecond {
		t.Fatalf("empty bucket: ok=%v wait=%v, want refused with wait <= 500ms", ok, wait)
	}
	now = now.Add(500 * time.Millisecond) // 2/s refills one token
	if ok, _ := b.Allow(); !ok {
		t.Fatal("refilled token refused")
	}
	now = now.Add(time.Hour) // never above the burst
	for i := 0; i < 2; i++ {
		if ok, _ := b.Allow(); !ok {
			t.Fatalf("burst token %d refused after idle", i)
		}
	}
	if ok, _ := b.Allow(); ok {
		t.Fatal("bucket exceeded its burst after a long idle")
	}
}

type denyAll struct{}

func (denyAll) Allow() (bool, time.Duration) { return false, 300 * time.Millisecond }

func TestWSAdmissionRejectsWith4429AndKeepsTicket(t *testing.T) {
	t.Parallel()
	gate := &switchGate{}
	e := newWSEnv(t, func(d *httpapi.Deps) {
		d.Admission = gate
		d.Jitter = func(time.Duration) time.Duration { return 0 }
	})
	tk := e.ticket(t)

	gate.deny.Store(true)
	conn, _, err := e.dial(t, tk)
	if err != nil {
		t.Fatalf("rejected handshake must still upgrade to carry the close code: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _, err = conn.Read(ctx)
	var ce websocket.CloseError
	if !errors.As(err, &ce) || ce.Code != protocol.CloseOverloaded || ce.Reason != "retry_after=1" {
		t.Fatalf("want close 4429 retry_after=1, got %v", err)
	}

	gate.deny.Store(false) // the same ticket still works: admission ran before redeem
	conn2, _, err := e.dial(t, tk)
	if err != nil {
		t.Fatalf("ticket was consumed by the rejected attempt: %v", err)
	}
	defer conn2.CloseNow()
	if f := readFrame(t, conn2); f.Op != "hello" {
		t.Fatalf("first frame=%+v", f)
	}
}

type switchGate struct{ deny atomic.Bool }

func (g *switchGate) Allow() (bool, time.Duration) {
	if g.deny.Load() {
		return denyAll{}.Allow()
	}
	return true, 0
}

func TestInternalStatsAuth(t *testing.T) {
	t.Parallel()
	const key = "stats-test-key"
	e := newWSEnv(t, func(d *httpapi.Deps) { d.InternalKey = key })
	unconfigured := newWSEnv(t)

	get := func(base, k string) (*http.Response, map[string]any) {
		req, _ := http.NewRequest(http.MethodGet, base+"/internal/v1/stats", nil)
		if k != "" {
			req.Header.Set("X-Glitch-Internal-Key", k)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		out := map[string]any{}
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res, out
	}
	if res, _ := get(e.srv.URL, ""); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing key: %d, want 401", res.StatusCode)
	}
	if res, _ := get(e.srv.URL, "wrong"); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong key: %d, want 401", res.StatusCode)
	}
	if res, _ := get(unconfigured.srv.URL, key); res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("no key configured: %d, want 503", res.StatusCode)
	}

	conn, _, err := e.dial(t, e.ticket(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	readFrame(t, conn) // hello: the client is registered
	res, out := get(e.srv.URL, key)
	if res.StatusCode != http.StatusOK || out["connections"] != float64(1) || out["users"] != float64(1) || out["draining"] != false {
		t.Fatalf("stats=%d %v", res.StatusCode, out)
	}
	for _, k := range []string{"channels", "queued_frames", "max_queue_depth", "dropped_events", "admission_rejected"} {
		if _, ok := out[k]; !ok {
			t.Fatalf("stats missing %q: %v", k, out)
		}
	}
}
