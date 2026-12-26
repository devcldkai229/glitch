package obs

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/sony/gobreaker/v2"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

var (
	httpRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_server_requests_total", Help: "HTTP requests by route pattern, method and status code.",
	}, []string{"service", "route", "method", "code"})
	httpDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "http_server_request_duration_seconds", Help: "HTTP request latency by route pattern.",
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
	}, []string{"service", "route", "method"})
	breakerState = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "circuit_breaker_state", Help: "0 closed, 1 half-open, 2 open.",
	}, []string{"service", "target"})
	outboundCalls = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "outbound_calls_total", Help: "Calls to other services by target and outcome (ok, error, rejected by an open breaker).",
	}, []string{"service", "target", "outcome"})
)

func init() {
	Registry.MustRegister(httpRequests, httpDuration, breakerState, outboundCalls)
}

// observe records v and, when the request's span is sampled, attaches its
// trace_id as an exemplar: a latency spike on a Grafana panel links to one
// real trace of that spike (GL-ADR-061, metrics §6). Exemplars carry the
// trace id only, never a user or request id.
func observe(o prometheus.Observer, ctx context.Context, v float64) {
	if sc := trace.SpanContextFromContext(ctx); sc.IsSampled() {
		if eo, ok := o.(prometheus.ExemplarObserver); ok {
			eo.ObserveWithExemplar(v, prometheus.Labels{"trace_id": sc.TraceID().String()})
			return
		}
	}
	o.Observe(v)
}

// Observe is observe for other packages' histograms (obsgrpc, workers).
func Observe(o prometheus.Observer, ctx context.Context, v float64) { observe(o, ctx, v) }

type recorder struct {
	http.ResponseWriter
	code int
}

func (r *recorder) WriteHeader(code int) {
	r.code = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// HTTP wraps a ServeMux: one server span per request (W3C traceparent in,
// named by the route pattern), RED metrics by route, and one log line per
// request at debug (errors ≥ 500 at warn). Bodies, tokens and query strings
// are never logged; the route pattern keeps metric cardinality bounded.
//
// Beyond HTTP_MAX_INFLIGHT requests at once it answers 503 (see shed).
func HTTP(service string, mux http.Handler) http.Handler {
	traced := otelhttp.NewHandler(serve(service, shed(service, mux)), service, otelhttp.WithFilter(func(r *http.Request) bool {
		return r.URL.Path != "/health/live" && r.URL.Path != "/health/ready"
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A WebSocket upgrade needs the server's own ResponseWriter (Hijack):
		// no wrapper and no span around a connection that lives for hours, but
		// the upgrade is still counted (code 101).
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			start := time.Now()
			mux.ServeHTTP(w, r)
			route := r.Pattern
			if route == "" {
				route = "unmatched"
			}
			httpRequests.WithLabelValues(service, route, r.Method, "101").Inc()
			httpDuration.WithLabelValues(service, route, r.Method).Observe(time.Since(start).Seconds())
			return
		}
		traced.ServeHTTP(w, r)
	})
}

func serve(service string, mux http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		r = correlate(w, r)
		rec := &recorder{ResponseWriter: w, code: http.StatusOK}
		mux.ServeHTTP(rec, r)
		route := r.Pattern // set by ServeMux on this request
		if route == "" {
			route = "unmatched"
		}
		elapsed := time.Since(start)
		httpRequests.WithLabelValues(service, route, r.Method, strconv.Itoa(rec.code)).Inc()
		observe(httpDuration.WithLabelValues(service, route, r.Method), r.Context(), elapsed.Seconds())
		span := trace.SpanFromContext(r.Context())
		span.SetName(route)
		span.SetAttributes(attribute.String("http.route", route))
		lvl := slog.LevelDebug
		if rec.code >= 500 {
			lvl = slog.LevelWarn
		}
		span.SetAttributes(attribute.String("glitch.request_id", RequestID(r.Context())))
		slog.Log(r.Context(), lvl, "http", "route", route, "method", r.Method, "status", rec.code,
			"duration_ms", elapsed.Milliseconds())
	})
}

// Client is an http.Client whose calls carry the trace context (traceparent)
// and open a client span.
func Client(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: otelhttp.NewTransport(http.DefaultTransport)}
}

// ErrOpen: the breaker of a dependency is open; the call was not made.
var ErrOpen = errors.New("obs: dependency unavailable (circuit open)")

// Breaker guards calls to one dependency: after 5 consecutive failures (or
// ≥ 50 % of ≥ 20 calls in 30 s) it opens for 10 s and fails fast, then lets
// a few calls probe. Callers map ErrOpen to "unavailable" and degrade.
type Breaker struct {
	service, target string
	cb              *gobreaker.CircuitBreaker[struct{}]
}

// NewBreaker builds the breaker of one target (e.g. "broadcast").
func NewBreaker(service, target string) *Breaker {
	b := &Breaker{service: service, target: target}
	b.cb = gobreaker.NewCircuitBreaker[struct{}](gobreaker.Settings{
		Name:     target,
		Interval: 30 * time.Second,
		Timeout:  10 * time.Second,
		ReadyToTrip: func(c gobreaker.Counts) bool {
			return c.ConsecutiveFailures >= 5 || (c.Requests >= 20 && c.TotalFailures*2 >= c.Requests)
		},
		OnStateChange: func(name string, from, to gobreaker.State) {
			breakerState.WithLabelValues(service, name).Set(float64(to))
			slog.Warn("obs: circuit breaker", "target", name, "from", from.String(), "to", to.String())
		},
	})
	breakerState.WithLabelValues(service, target).Set(0)
	return b
}

// Do runs fn through the breaker. Errors that are the caller's fault (fn
// returns them wrapped with Benign) do not count as dependency failures.
func (b *Breaker) Do(ctx context.Context, fn func(context.Context) error) error {
	var benign error
	_, err := b.cb.Execute(func() (struct{}, error) {
		err := fn(ctx)
		var be benignError
		if errors.As(err, &be) {
			benign = be.err
			return struct{}{}, nil
		}
		return struct{}{}, err
	})
	switch {
	case errors.Is(err, gobreaker.ErrOpenState), errors.Is(err, gobreaker.ErrTooManyRequests):
		outboundCalls.WithLabelValues(b.service, b.target, "rejected").Inc()
		return ErrOpen
	case err != nil:
		outboundCalls.WithLabelValues(b.service, b.target, "error").Inc()
		return err
	}
	outboundCalls.WithLabelValues(b.service, b.target, "ok").Inc()
	return benign
}

type benignError struct{ err error }

func (b benignError) Error() string { return b.err.Error() }
func (b benignError) Unwrap() error { return b.err }

// Benign marks an error that is a valid answer of a healthy dependency (404,
// 403, validation): returned as is, never trips the breaker.
func Benign(err error) error {
	if err == nil {
		return nil
	}
	return benignError{err}
}
