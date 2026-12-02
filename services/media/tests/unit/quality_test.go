package unit_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	httpapi "github.com/devcldkai229/glitch/services/media/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/media/internal/auth"
)

type tokenVerifier map[string]auth.Claims

func (v tokenVerifier) Verify(_ context.Context, bearer string) (auth.Claims, error) {
	if c, ok := v[strings.TrimPrefix(bearer, "Bearer ")]; ok {
		return c, nil
	}
	return auth.Claims{}, errors.New("bad token")
}

// Client WebRTC quality reports (GL-ADR-061): authenticated, validated,
// rate-limited per user, recorded with bounded labels only.
func TestQualityReports(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	lim := &httpapi.QualityLimiter{Every: 10 * time.Second, Now: func() time.Time { return now }}
	v := tokenVerifier{
		"tok-a": {Subject: "a", Issuer: "iss", TokenUse: "access"},
		"tok-b": {Subject: "b", Issuer: "iss", TokenUse: "access"},
	}
	mux := httpapi.NewMux(httpapi.Deps{Verifier: v, Quality: lim})
	post := func(token, body string) int {
		r := httptest.NewRequest(http.MethodPost, "/v1/voice/quality", strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}
	good := `{"context":"live","samples":[{"kind":"video","direction":"inbound","loss":0.03,"jitter_ms":25,"rtt_ms":120,"freezes":2},
		{"kind":"audio","direction":"outbound","loss":0.001,"rtt_ms":110}]}`
	count := func(m string) int { return testutil.CollectAndCount(obs.Registry, m) }

	if c := post("", good); c != http.StatusUnauthorized {
		t.Fatalf("missing token: %d", c)
	}
	for _, bad := range []string{
		`{"context":"room-123","samples":[{"kind":"audio","direction":"inbound","loss":0.1}]}`,
		`{"context":"voice","samples":[]}`,
		`{"context":"voice","samples":[{"kind":"audio","direction":"inbound","loss":1.5}]}`,
		`{"context":"voice","samples":[{"kind":"screen","direction":"inbound"}]}`,
		`{"context":"voice","samples":[{"kind":"audio","direction":"inbound","rtt_ms":-1}]}`,
	} {
		if c := post("tok-a", bad); c != http.StatusBadRequest {
			t.Fatalf("invalid %s accepted: %d", bad, c)
		}
	}
	if c := post("tok-a", good); c != http.StatusNoContent {
		t.Fatalf("good report: %d", c)
	}
	if n := count("webrtc_client_packet_loss_ratio"); n != 2 {
		t.Fatalf("loss series = %d, want 2 (video inbound, audio outbound)", n)
	}
	if n := count("webrtc_client_jitter_seconds"); n != 1 {
		t.Fatalf("jitter series = %d (inbound only)", n)
	}
	// Same user again within 10 s: dropped (204, nothing observed); another user is fine.
	before := rtcReports(t, "live", "accepted")
	_ = post("tok-a", good)
	if got := rtcReports(t, "live", "accepted"); got != before {
		t.Fatal("second report within the interval was recorded")
	}
	_ = post("tok-b", good)
	now = now.Add(11 * time.Second)
	_ = post("tok-a", good)
	if got := rtcReports(t, "live", "accepted"); got != before+2 {
		t.Fatalf("accepted = %v, want %v", got, before+2)
	}
}

// rtcReports reads webrtc_client_reports_total{context,outcome} from the registry.
func rtcReports(t *testing.T, ctx, outcome string) float64 {
	t.Helper()
	mfs, err := obs.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range mfs {
		if mf.GetName() != "webrtc_client_reports_total" {
			continue
		}
		for _, m := range mf.GetMetric() {
			l := map[string]string{}
			for _, lp := range m.GetLabel() {
				l[lp.GetName()] = lp.GetValue()
			}
			if l["context"] == ctx && l["outcome"] == outcome {
				return m.GetCounter().GetValue()
			}
		}
	}
	return 0
}
