// Package events is the GLITCH event envelope convention (GL-ADR-051):
// CloudEvents 1.0 in binary mode over SNS / SQS message attributes (ce_*,
// the Kafka binding's prefix; the body stays the domain envelope), plus the
// W3C trace context, so one trace runs request → outbox → relay → broker →
// consumer.
//
// Producers store TraceParent(ctx) with the outbox row in the same
// transaction; the relay continues it with FromTraceParent and sends
// Attributes; consumers call Extract on the received attributes.
package events

import (
	"context"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// SpecVersion is the CloudEvents version GLITCH emits.
const SpecVersion = "1.0"

// Meta are the CloudEvents context attributes of one event.
type Meta struct {
	ID     string    // ce_id: the outbox event id (consumers dedupe on it)
	Source string    // ce_source: "/glitch/<service>"
	Type   string    // ce_type: "com.glitch.<event_type>" (e.g. com.glitch.broadcast.started)
	Time   time.Time // ce_time: when it happened
}

// Type names an event type the CloudEvents way (reverse DNS prefix).
func Type(eventType string) string { return "com.glitch." + eventType }

func propagator() propagation.TextMapPropagator {
	if p := otel.GetTextMapPropagator(); p != nil && len(p.Fields()) > 0 {
		return p
	}
	return propagation.TraceContext{}
}

// Attributes are the message attributes of an event: the required ce_*
// context attributes plus traceparent / tracestate of the span in ctx.
// SNS and SQS allow 10 attributes per message: these take at most 7, leaving
// room for routing attributes (event_type, community_id). The body is always
// JSON and carries the aggregate, so datacontenttype / subject are omitted.
func Attributes(ctx context.Context, m Meta) map[string]string {
	out := map[string]string{
		"ce_specversion": SpecVersion,
		"ce_id":          m.ID,
		"ce_source":      m.Source,
		"ce_type":        m.Type,
		"ce_time":        m.Time.UTC().Format(time.RFC3339Nano),
	}
	propagator().Inject(ctx, propagation.MapCarrier(out))
	return out
}

// TraceParent is the W3C traceparent of the span in ctx ("" when there is
// none or it is not sampled-in): stored with an outbox row.
func TraceParent(ctx context.Context) string {
	if !trace.SpanContextFromContext(ctx).IsValid() {
		return ""
	}
	c := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, c)
	return c["traceparent"]
}

// FromTraceParent returns ctx with the stored traceparent as remote parent
// (ctx unchanged when tp is empty or malformed).
func FromTraceParent(ctx context.Context, tp string) context.Context {
	if tp == "" {
		return ctx
	}
	return propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{"traceparent": tp})
}

// Extract returns ctx carrying the trace context of received attributes,
// with the event id as causation_id (GL-ADR-061): every log line and call
// made while handling the event names the event that caused it.
func Extract(ctx context.Context, attrs map[string]string) context.Context {
	ctx = propagator().Extract(ctx, propagation.MapCarrier(attrs))
	return obs.WithCorrelation(ctx, "", "", attrs["ce_id"])
}

// Start opens a producer (publishing) or consumer (handling) span named
// "<verb> <event type>".
func Start(ctx context.Context, kind trace.SpanKind, verb, eventType string) (context.Context, trace.Span) {
	return otel.Tracer("glitch/events").Start(ctx, verb+" "+eventType, trace.WithSpanKind(kind))
}
