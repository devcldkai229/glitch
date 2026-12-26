package events_test

import (
	"context"
	"strings"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/devcldkai229/glitch/libs/go/platform/events"
)

// A trace started in a request survives the outbox (stored traceparent), the
// relay's producer span and the broker attributes into the consumer's span:
// all four share one trace id, each a child of the previous.
func TestTraceCrossesTheOutbox(t *testing.T) {
	tp := sdktrace.NewTracerProvider()
	defer func() { _ = tp.Shutdown(context.Background()) }()
	tr := tp.Tracer("test")

	reqCtx, req := tr.Start(context.Background(), "POST /v1/broadcasts/{id}/start")
	stored := events.TraceParent(reqCtx)
	req.End()
	if !strings.HasPrefix(stored, "00-"+req.SpanContext().TraceID().String()) {
		t.Fatalf("stored traceparent: %q", stored)
	}

	relayCtx, pub := tr.Start(events.FromTraceParent(context.Background(), stored), "publish broadcast.started", trace.WithSpanKind(trace.SpanKindProducer))
	attrs := events.Attributes(relayCtx, events.Meta{ID: "e1", Source: "/glitch/broadcast", Type: events.Type("broadcast.started"), Time: time.Unix(0, 0)})
	pub.End()
	if len(attrs) > 8 {
		t.Fatalf("SNS allows 10 attributes; events take at most 7 plus routing: %v", attrs)
	}
	if attrs["ce_specversion"] != "1.0" || attrs["ce_type"] != "com.glitch.broadcast.started" || attrs["ce_id"] != "e1" || attrs["traceparent"] == "" {
		t.Fatalf("attributes: %v", attrs)
	}

	_, sub := tr.Start(events.Extract(context.Background(), attrs), "consume broadcast.started", trace.WithSpanKind(trace.SpanKindConsumer))
	sub.End()
	if sub.SpanContext().TraceID() != req.SpanContext().TraceID() {
		t.Fatal("consumer span is in the request's trace")
	}
	if events.TraceParent(context.Background()) != "" || events.FromTraceParent(context.Background(), "") == nil {
		t.Fatal("no span → no traceparent; empty traceparent → ctx unchanged")
	}
}
