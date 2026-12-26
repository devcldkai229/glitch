package obs_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Test material is built at runtime so no credential-shaped literal sits in
// the repository (secrets handling).
func fakeJWT() string {
	return "eyJ" + strings.Repeat("a", 12) + "." + "eyJ" + strings.Repeat("b", 12) + "." + strings.Repeat("c", 16)
}
func fakeAWSKey() string { return "AK" + "IA" + strings.Repeat("Q", 16) }
func fakeHook() string {
	return "https://hooks." + "slack.com/services/" + "T0/B0/" + strings.Repeat("z", 8)
}

// Secrets never reach a log line (logging contract §5): by key, by value
// (JWT, bearer, Slack webhook, AWS key, Luhn-valid card number), inside
// groups and errors; non-secrets (ids, timestamps, token_use) survive.
func TestLogRedaction(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(obs.NewRedactingHandler(slog.NewJSONHandler(&buf, nil)))
	jwt, aws, hook := fakeJWT(), fakeAWSKey(), fakeHook()
	bearer := "Bearer " + strings.Repeat("t", 24)
	log.Info("login failed for "+bearer,
		"authorization", "x", "refresh_token", "r-1", "password", "pw-1", "signature", "sig-1",
		"note", "token "+jwt, "card", "4242 4242 4242 4242", "hook", hook,
		"aws", "key "+aws, "order_code", "1764654321123", "token_use", "access",
		"err", errors.New("upstream said "+jwt),
		slog.Group("req", "cookie", "sid=1", "route", "POST /v1/topups"))
	out := buf.String()
	for _, leak := range []string{"pw-1", "sig-1", "r-1", jwt, "4242 4242 4242 4242", hook, aws, "sid=1", bearer} {
		if strings.Contains(out, leak) {
			t.Fatalf("leaked %q in %s", leak, out)
		}
	}
	for _, keep := range []string{`"order_code":"1764654321123"`, `"token_use":"access"`, `"route":"POST /v1/topups"`} {
		if !strings.Contains(out, keep) {
			t.Fatalf("over-redacted %q in %s", keep, out)
		}
	}
}

// One request: a request id is assigned (or kept from a well-formed header),
// echoed, carried as baggage to outbound calls, and the correlation id
// defaults to it.
func TestRequestAndCorrelationIDs(t *testing.T) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	var seenRID, seenCID, outBaggage string
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { outBaggage = r.Header.Get("baggage") }))
	defer down.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/x", func(w http.ResponseWriter, r *http.Request) {
		seenRID, seenCID = obs.RequestID(r.Context()), obs.CorrelationID(r.Context())
		req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, down.URL, nil)
		if resp, err := obs.Client(0).Do(req); err == nil {
			_ = resp.Body.Close()
		}
	})
	h := obs.HTTP("t", mux)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/x", nil))
	if seenRID == "" || rec.Header().Get(obs.HeaderRequestID) != seenRID || seenCID != seenRID {
		t.Fatalf("generated id: rid=%q header=%q cid=%q", seenRID, rec.Header().Get(obs.HeaderRequestID), seenCID)
	}
	if !strings.Contains(outBaggage, "glitch.request_id="+seenRID) {
		t.Fatalf("request id travels as baggage: %q", outBaggage)
	}
	r := httptest.NewRequest(http.MethodGet, "/v1/x", nil)
	r.Header.Set(obs.HeaderRequestID, "edge-req-12345678")
	h.ServeHTTP(httptest.NewRecorder(), r)
	if seenRID != "edge-req-12345678" {
		t.Fatalf("well-formed inbound id kept: %q", seenRID)
	}
	r = httptest.NewRequest(http.MethodGet, "/v1/x", nil)
	r.Header.Set(obs.HeaderRequestID, "bad id with spaces; x")
	h.ServeHTTP(httptest.NewRecorder(), r)
	if seenRID == "bad id with spaces; x" {
		t.Fatal("malformed inbound id replaced")
	}
}

// A sampled request's latency observation carries its trace id as an
// exemplar on the OpenMetrics exposition.
func TestLatencyExemplars(t *testing.T) {
	tp := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()))
	otel.SetTracerProvider(tp)
	defer func() { _ = tp.Shutdown(context.Background()) }()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/ex", func(http.ResponseWriter, *http.Request) {})
	obs.HTTP("exemplar-test", mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/ex", nil))

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Accept", "application/openmetrics-text; version=1.0.0")
	rec := httptest.NewRecorder()
	promhttp.HandlerFor(obs.Registry, promhttp.HandlerOpts{EnableOpenMetrics: true}).ServeHTTP(rec, req)
	for _, line := range strings.Split(rec.Body.String(), "\n") {
		if strings.Contains(line, `service="exemplar-test"`) && strings.Contains(line, "_bucket") && strings.Contains(line, `# {trace_id="`) {
			return
		}
	}
	t.Fatal("no exemplar with trace_id on the latency histogram")
}
