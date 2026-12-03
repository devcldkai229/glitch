package obs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// errUpstream5xx marks a 5xx answer as a dependency failure inside the
// breaker; the caller still receives the response and maps it as before.
var errUpstream5xx = errors.New("obs: upstream 5xx")

// breakerTransport runs every request through a Breaker. Transport errors and
// 5xx answers count as failures; any other status is a valid answer of a
// healthy dependency (404, 403, 409 …). A request the caller cancelled does
// not count either way. While the breaker is open the request is not sent and
// RoundTrip returns an error wrapping ErrOpen, which every internal client
// already maps to "unavailable" (fail closed).
type breakerTransport struct {
	b    *Breaker
	next http.RoundTripper
}

func (t breakerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	var res *http.Response
	err := t.b.Do(r.Context(), func(context.Context) error {
		var err error
		res, err = t.next.RoundTrip(r) //nolint:bodyclose // the caller closes the body
		switch {
		case err != nil && r.Context().Err() != nil:
			return Benign(err) // the caller gave up; says nothing about the dependency
		case err != nil:
			return err
		case res.StatusCode >= 500:
			return errUpstream5xx
		}
		return nil
	})
	switch {
	case errors.Is(err, ErrOpen):
		return nil, fmt.Errorf("%s: %w", t.b.target, ErrOpen)
	case errors.Is(err, errUpstream5xx):
		return res, nil
	}
	return res, err
}

// BreakerClient is Client(timeout) guarded by b: the client of one internal
// dependency (GL-ADR-049). Share one Breaker per target within a process.
func BreakerClient(timeout time.Duration, b *Breaker) *http.Client {
	return &http.Client{Timeout: timeout, Transport: breakerTransport{b: b, next: otelhttp.NewTransport(http.DefaultTransport)}}
}
