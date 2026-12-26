// Package obs is the observability baseline of a GLITCH Go service
// (GL-ADR-049): structured JSON logs, OpenTelemetry traces, Prometheus RED
// metrics and circuit breakers for outbound calls.
//
// Shared Go module (GL-ADR-050): services require
// github.com/devcldkai229/glitch/libs/go/platform with a replace to
// ../../libs/go/platform, so there is one copy and one test suite.
//
// Environment (all optional):
//
//	LOG_FORMAT                   json (default) | text
//	LOG_LEVEL                    debug | info (default) | warn | error
//	OTEL_EXPORTER_OTLP_ENDPOINT  e.g. http://localhost:4318 — traces off when unset
//	OTEL_TRACES_SAMPLER_ARG      head sampling ratio 0..1 (default 1 locally)
//	METRICS_ADDR                 e.g. 127.0.0.1:9094 — /metrics off when unset
package obs

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

// Registry holds this process's metrics (no global default registry, so a
// test can build several).
var Registry = prometheus.NewRegistry()

func init() {
	// Go keeps 2 idle connections per host by default. Services call a few
	// hosts very often, so under load nearly every call would open (and leave
	// in TIME_WAIT) a new TCP connection. Every client here builds on
	// DefaultTransport.
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		t.MaxIdleConns = 1024
		t.MaxIdleConnsPerHost = 128
	}
	Registry.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
}

// processService is the service name given to Setup, for shared code that
// labels metrics by service (ServiceName).
var processService atomic.Value

// ServiceName is the service of this process as given to Setup ("unknown"
// before Setup). Copied adapters use it instead of a hard-coded name.
func ServiceName() string {
	if s, ok := processService.Load().(string); ok && s != "" {
		return s
	}
	return "unknown"
}

// Setup configures logging and tracing for one process (unit = "api",
// "outbox-relay", …) and returns a shutdown that flushes pending spans.
func Setup(ctx context.Context, service, unit string) func(context.Context) error {
	level := slog.LevelInfo
	switch strings.ToLower(os.Getenv("LOG_LEVEL")) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	opts := &slog.HandlerOptions{Level: level}
	var h slog.Handler = slog.NewJSONHandler(os.Stderr, opts)
	if strings.EqualFold(os.Getenv("LOG_FORMAT"), "text") {
		h = slog.NewTextHandler(os.Stderr, opts)
	}
	// Redaction under everything: no secret reaches stderr (logging contract §5).
	slog.SetDefault(slog.New(traceHandler{redactHandler{h}}).With("service", service, "unit", unit))
	log.SetOutput(stdlog{}) // log.Printf and log.Fatal go through this handler too
	processService.Store(service)

	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if endpoint == "" {
		return func(context.Context) error { return nil }
	}
	exp, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(strings.TrimRight(endpoint, "/")+"/v1/traces"))
	if err != nil {
		log.Printf("obs: traces off: %v", err)
		return func(context.Context) error { return nil }
	}
	ratio := 1.0
	if v, err := strconv.ParseFloat(os.Getenv("OTEL_TRACES_SAMPLER_ARG"), 64); err == nil && v >= 0 && v <= 1 {
		ratio = v
	}
	res, _ := resource.Merge(resource.Default(), resource.NewWithAttributes(semconv.SchemaURL,
		semconv.ServiceName(service), semconv.ServiceInstanceID(unit+"@"+hostname())))
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp, sdktrace.WithBatchTimeout(2*time.Second)),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
	)
	otel.SetTracerProvider(tp)
	slog.Info("obs: traces on", "endpoint", endpoint, "ratio", ratio)
	return tp.Shutdown
}

func hostname() string {
	h, _ := os.Hostname()
	return h
}

// traceHandler adds trace_id / span_id to every record logged with a context
// that carries a span, so logs and traces join.
type traceHandler struct{ slog.Handler }

func (t traceHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r.AddAttrs(slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
	}
	if ctx != nil {
		for k, v := range map[string]string{"request_id": RequestID(ctx), "correlation_id": CorrelationID(ctx), "causation_id": CausationID(ctx)} {
			if v != "" {
				r.AddAttrs(slog.String(k, v))
			}
		}
	}
	return t.Handler.Handle(ctx, r)
}

func (t traceHandler) WithAttrs(a []slog.Attr) slog.Handler {
	return traceHandler{t.Handler.WithAttrs(a)}
}
func (t traceHandler) WithGroup(n string) slog.Handler { return traceHandler{t.Handler.WithGroup(n)} }

// ServeMetrics serves /metrics on METRICS_ADDR (or fallback) until ctx ends.
// Bind it to loopback: it is for the local Prometheus, never routed by Traefik.
func ServeMetrics(ctx context.Context, fallback string) {
	addr := os.Getenv("METRICS_ADDR")
	if addr == "" {
		addr = fallback
	}
	if addr == "" || addr == "off" {
		return
	}
	mux := http.NewServeMux()
	// OpenMetrics so exemplars (trace ids on histogram buckets) are exposed.
	mux.Handle("GET /metrics", promhttp.HandlerFor(Registry, promhttp.HandlerOpts{Registry: Registry, EnableOpenMetrics: true}))
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(c)
	}()
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Warn("obs: metrics server", "addr", addr, "err", err)
		}
	}()
}
