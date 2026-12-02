package postgres

import (
	"context"

	"github.com/devcldkai229/glitch/libs/go/platform/events"
)

// traceOf is the W3C traceparent of ctx for outbox_events.traceparent
// (GL-ADR-051, R-12): the relay continues the producing request's trace. nil
// when there is no span (tests, background jobs).
func traceOf(ctx context.Context) *string {
	if ctx == nil {
		return nil
	}
	tp := events.TraceParent(ctx)
	if tp == "" {
		return nil
	}
	return &tp
}
