// Package obsgrpc carries GLITCH observability over gRPC (GL-ADR-027,
// GL-ADR-061): the W3C trace context and baggage (request / correlation ids)
// cross every internal gRPC call, each call is a span, and RED metrics are
// recorded per method with bounded labels (the full method name, the status
// code). Without it a trace stops at Messaging → Community authz.
//
//	server: grpc.NewServer(grpc.ChainUnaryInterceptor(obsgrpc.UnaryServer("community"), auth…))
//	client: grpc.NewClient(addr, grpc.WithChainUnaryInterceptor(obsgrpc.UnaryClient("messaging", "community")))
package obsgrpc

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

var (
	serverHandled = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "grpc_server_handled_total", Help: "gRPC calls handled by method and status code.",
	}, []string{"service", "method", "code"})
	serverDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "grpc_server_handling_seconds", Help: "gRPC server latency by method.",
		Buckets: []float64{.001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 2.5},
	}, []string{"service", "method"})
	clientHandled = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "grpc_client_handled_total", Help: "gRPC calls made by target, method and status code.",
	}, []string{"service", "target", "method", "code"})
	clientDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "grpc_client_handling_seconds", Help: "gRPC client latency by target and method.",
		Buckets: []float64{.001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 2.5},
	}, []string{"service", "target", "method"})
)

func init() {
	obs.Registry.MustRegister(serverHandled, serverDuration, clientHandled, clientDuration)
}

// carrier adapts gRPC metadata to the OpenTelemetry propagator.
type carrier metadata.MD

func (c carrier) Get(k string) string {
	if v := metadata.MD(c).Get(k); len(v) > 0 {
		return v[0]
	}
	return ""
}
func (c carrier) Set(k, v string) { metadata.MD(c).Set(k, v) }
func (c carrier) Keys() []string {
	out := make([]string, 0, len(c))
	for k := range c {
		out = append(out, k)
	}
	return out
}

func propagator() propagation.TextMapPropagator {
	if p := otel.GetTextMapPropagator(); p != nil && len(p.Fields()) > 0 {
		return p
	}
	return propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{})
}

// short is "Check" from "/glitch.community.v1.AuthzService/Check" plus the
// service, which stays bounded (methods are a fixed set).
func short(full string) string { return strings.TrimPrefix(full, "/") }

// UnaryServer opens a server span continuing the caller's trace, restores the
// caller's baggage (request / correlation ids) and records RED metrics.
func UnaryServer(service string) grpc.UnaryServerInterceptor {
	tracer := otel.Tracer("glitch/grpc")
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		md, _ := metadata.FromIncomingContext(ctx)
		ctx = propagator().Extract(ctx, carrier(md.Copy()))
		method := short(info.FullMethod)
		ctx, span := tracer.Start(ctx, method, trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(attribute.String("rpc.system", "grpc"), attribute.String("rpc.method", method)))
		defer span.End()
		start := time.Now()
		resp, err := handler(ctx, req)
		code := status.Code(err)
		if err != nil {
			span.SetStatus(codes.Error, code.String())
			if code.String() == "Internal" || code.String() == "Unknown" {
				slog.WarnContext(ctx, "grpc", "method", method, "code", code.String())
			}
		}
		span.SetAttributes(attribute.String("rpc.grpc.status_code", code.String()))
		serverHandled.WithLabelValues(service, method, code.String()).Inc()
		obs.Observe(serverDuration.WithLabelValues(service, method), ctx, time.Since(start).Seconds())
		return resp, err
	}
}

// UnaryClient opens a client span, injects the trace context and baggage
// into the outgoing metadata, and records RED metrics per target.
func UnaryClient(service, target string) grpc.UnaryClientInterceptor {
	tracer := otel.Tracer("glitch/grpc")
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		m := short(method)
		ctx, span := tracer.Start(ctx, m, trace.WithSpanKind(trace.SpanKindClient),
			trace.WithAttributes(attribute.String("rpc.system", "grpc"), attribute.String("rpc.method", m), attribute.String("peer.service", target)))
		defer span.End()
		md, ok := metadata.FromOutgoingContext(ctx)
		if ok {
			md = md.Copy()
		} else {
			md = metadata.MD{}
		}
		propagator().Inject(ctx, carrier(md))
		ctx = metadata.NewOutgoingContext(ctx, md)
		start := time.Now()
		err := invoker(ctx, method, req, reply, cc, opts...)
		code := status.Code(err)
		if err != nil {
			span.SetStatus(codes.Error, code.String())
		}
		clientHandled.WithLabelValues(service, target, m, code.String()).Inc()
		obs.Observe(clientDuration.WithLabelValues(service, target, m), ctx, time.Since(start).Seconds())
		return err
	}
}
