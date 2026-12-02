package obs_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sort"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Instrumentation overhead (GL-ADR-061 verification): the same handler served
// bare and through obs.HTTP (server span, RED metrics, exemplar, correlation
// ids, request log through the redacting handler), with every request sampled
// and spans batched to an in-memory exporter; the log level is INFO, the
// default, so the per-request debug line is built but not written. The
// benchmark reports latency percentiles (p50/p90/p95/p99, in µs) so the cost
// is read as a distribution, not only a mean. Each sample is one request on
// Linux; on Windows it is the mean of 20 requests because the clock is too
// coarse (that smooths the tail). Reference numbers come from Linux:
//
//	go test ./obs -run '^$' -bench Overhead -benchtime 200000x
func BenchmarkOverhead(b *testing.B) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/channels/{cid}/messages", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusCreated)
	})

	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()), sdktrace.WithBatcher(exp))
	defer func() { _ = tp.Shutdown(context.Background()) }()
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	slog.SetDefault(slog.New(obs.NewRedactingHandler(slog.NewJSONHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelInfo}))))

	for _, c := range []struct {
		name string
		h    http.Handler
	}{{"bare", mux}, {"instrumented", obs.HTTP("bench", mux)}} {
		b.Run(c.name, func(b *testing.B) {
			batch := 1
			if runtime.GOOS == "windows" {
				batch = 20 // the Windows clock is too coarse for one request
			}
			lat := make([]time.Duration, 0, b.N/batch+1)
			b.ReportAllocs()
			b.ResetTimer()
			start := time.Now()
			for i := 0; i < b.N; i++ {
				req := httptest.NewRequest(http.MethodPost, "/v1/channels/0193/messages", nil)
				req.Header.Set("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
				rec := httptest.NewRecorder()
				c.h.ServeHTTP(rec, req)
				if rec.Code != http.StatusCreated {
					b.Fatalf("status %d", rec.Code)
				}
				if (i+1)%batch == 0 {
					lat = append(lat, time.Since(start)/time.Duration(batch))
					exp.Reset()
					start = time.Now()
				}
			}
			b.StopTimer()
			if len(lat) == 0 {
				return // a calibration run shorter than one batch
			}
			sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
			for _, p := range []struct {
				name string
				q    float64
			}{{"p50", .50}, {"p90", .90}, {"p95", .95}, {"p99", .99}} {
				b.ReportMetric(float64(lat[int(p.q*float64(len(lat)-1))].Nanoseconds())/1e3, p.name+"_µs")
			}
		})
	}
}
