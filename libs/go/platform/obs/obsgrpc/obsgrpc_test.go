package obsgrpc_test

import (
	"context"
	"net"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/test/bufconn"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/obsgrpc"
)

// A gRPC call continues the caller's trace (one trace id on both sides) and
// carries the request / correlation ids as baggage to the server.
func TestTraceAndBaggageCrossGRPC(t *testing.T) {
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))

	var serverRID, serverCID string
	var serverTrace trace.TraceID
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer(grpc.ChainUnaryInterceptor(obsgrpc.UnaryServer("svc-b"),
		func(ctx context.Context, req any, info *grpc.UnaryServerInfo, h grpc.UnaryHandler) (any, error) {
			serverRID, serverCID = obs.RequestID(ctx), obs.CorrelationID(ctx)
			serverTrace = trace.SpanContextFromContext(ctx).TraceID()
			return h(ctx, req)
		}))
	healthpb.RegisterHealthServer(srv, health.NewServer())
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	conn, err := grpc.NewClient("passthrough:///buf", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithChainUnaryInterceptor(obsgrpc.UnaryClient("svc-a", "svc-b")))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, root := otel.Tracer("t").Start(context.Background(), "root")
	ctx = obs.WithCorrelation(ctx, "req-12345678", "corr-12345678", "")
	if _, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{}); err != nil {
		t.Fatal(err)
	}
	root.End()
	if serverTrace != root.SpanContext().TraceID() {
		t.Fatalf("trace continues: %s vs %s", serverTrace, root.SpanContext().TraceID())
	}
	if serverRID != "req-12345678" || serverCID != "corr-12345678" {
		t.Fatalf("baggage crosses: %q %q", serverRID, serverCID)
	}
	kinds := map[trace.SpanKind]int{}
	for _, s := range sr.Ended() {
		kinds[s.SpanKind()]++
	}
	if kinds[trace.SpanKindClient] != 1 || kinds[trace.SpanKindServer] != 1 {
		t.Fatalf("one client and one server span: %v", kinds)
	}
}
