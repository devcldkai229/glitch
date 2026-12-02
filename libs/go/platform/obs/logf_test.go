package obs

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// Logf (the log.Printf replacement) writes through the contract chain: the
// formatted msg, its template, the level from the wording, trace and
// correlation ids from ctx, and redaction of secret values.
func TestLogfCarriesContext(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(traceHandler{redactHandler{slog.NewJSONHandler(&buf, nil)}}))
	defer slog.SetDefault(prev)

	tp := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()))
	defer func() { _ = tp.Shutdown(context.Background()) }()
	ctx, span := tp.Tracer("t").Start(context.Background(), "op")
	ctx = WithCorrelation(ctx, "req-12345678", "", "evt-00000001")
	Logf(ctx, "relay: publish %s failed: %v", "gift.sent", "Bearer "+strings.Repeat("t", 24))
	Logf(ctx, "relay: published %d events", 3)
	span.End()

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines: %q", buf.String())
	}
	var warn, info map[string]any
	_ = json.Unmarshal([]byte(lines[0]), &warn)
	_ = json.Unmarshal([]byte(lines[1]), &info)
	if warn["level"] != "WARN" || info["level"] != "INFO" {
		t.Fatalf("levels: %v %v", warn["level"], info["level"])
	}
	if warn["trace_id"] != span.SpanContext().TraceID().String() || warn["request_id"] != "req-12345678" || warn["causation_id"] != "evt-00000001" {
		t.Fatalf("correlation: %v", warn)
	}
	if warn["log_template"] != "relay: publish %s failed: %v" || strings.Contains(lines[0], strings.Repeat("t", 24)) {
		t.Fatalf("template or redaction: %s", lines[0])
	}
	if info["msg"] != "relay: published 3 events" {
		t.Fatalf("msg: %v", info["msg"])
	}
}
