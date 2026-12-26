package obs

import (
	"context"
	"net/http"
	"regexp"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/baggage"
)

// Correlation (GL-ADR-061, tracing §3). Every unit of work carries:
//
//	trace_id / span_id   W3C traceparent (OpenTelemetry)        one request's causal tree
//	request_id           X-Request-Id, else a new UUIDv7          one inbound request at the edge
//	correlation_id       W3C baggage glitch.correlation_id        one user-visible operation across
//	                                                              requests, events and workers
//	event_id / causation_id   set by consumers (events.Meta)       which event caused this work
//
// request_id and correlation_id travel as baggage, so every outbound call
// made with obs.Client (and every gRPC call through obsgrpc) forwards them
// and every log line written with the request's context shows them.

const (
	// HeaderRequestID is the inbound / outbound request id header.
	HeaderRequestID = "X-Request-Id"
	bagRequest      = "glitch.request_id"
	bagCorrelation  = "glitch.correlation_id"
	bagCausation    = "glitch.causation_id"
)

var validID = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,64}$`)

// WithCorrelation returns ctx carrying the ids as baggage (empty values are
// left as they are).
func WithCorrelation(ctx context.Context, requestID, correlationID, causationID string) context.Context {
	b := baggage.FromContext(ctx)
	for k, v := range map[string]string{bagRequest: requestID, bagCorrelation: correlationID, bagCausation: causationID} {
		if v == "" || !validID.MatchString(v) {
			continue
		}
		if m, err := baggage.NewMemberRaw(k, v); err == nil {
			if nb, err := b.SetMember(m); err == nil {
				b = nb
			}
		}
	}
	return baggage.ContextWithBaggage(ctx, b)
}

// RequestID, CorrelationID and CausationID read the ids from ctx ("" when absent).
func RequestID(ctx context.Context) string {
	return baggage.FromContext(ctx).Member(bagRequest).Value()
}

// CorrelationID is the operation id (equals the first request id when no caller set one).
func CorrelationID(ctx context.Context) string {
	return baggage.FromContext(ctx).Member(bagCorrelation).Value()
}

// CausationID is the event (or request) that caused this work.
func CausationID(ctx context.Context) string {
	return baggage.FromContext(ctx).Member(bagCausation).Value()
}

// correlate assigns the request id (inbound header when well formed, else a
// new UUIDv7) and the correlation id (inbound baggage, else the request id),
// echoes X-Request-Id on the response, and returns the request with ctx.
func correlate(w http.ResponseWriter, r *http.Request) *http.Request {
	ctx := r.Context()
	rid := r.Header.Get(HeaderRequestID)
	if !validID.MatchString(rid) {
		if prev := RequestID(ctx); prev != "" {
			rid = prev
		} else {
			rid = uuid.Must(uuid.NewV7()).String()
		}
	}
	cid := CorrelationID(ctx)
	if cid == "" {
		cid = rid
	}
	w.Header().Set(HeaderRequestID, rid)
	return r.WithContext(WithCorrelation(ctx, rid, cid, ""))
}
