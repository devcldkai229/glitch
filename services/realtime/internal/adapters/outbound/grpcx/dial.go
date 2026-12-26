// Package grpcx dials internal gRPC services (GL-ADR-027): persistent
// HTTP/2 connections, per-call internal key in metadata, keepalive. The
// transport is plaintext inside the service network (same trust boundary as
// the internal REST routes); TLS is a deployment concern (see the ADR).
package grpcx

import (
	"context"
	"errors"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/obsgrpc"
)

// MetadataKey carries the internal key.
const MetadataKey = "x-glitch-internal-key"

type keyCreds struct{ key string }

func (k keyCreds) GetRequestMetadata(context.Context, ...string) (map[string]string, error) {
	return map[string]string{MetadataKey: k.key}, nil
}

func (keyCreds) RequireTransportSecurity() bool { return false }

// MinKeyLen rejects empty or placeholder-sized keys (dev keys are 64 hex chars).
const MinKeyLen = 16

// Dial returns a lazily connecting client connection, or nil when addr is
// empty (callers then use REST). A configured address without a usable key
// is a startup error, not a silent stream of Unauthenticated calls. Extra
// interceptors (the dependency's circuit breaker) run inside the trace span.
func Dial(addr, internalKey string, extra ...grpc.UnaryClientInterceptor) (*grpc.ClientConn, error) {
	if addr == "" {
		return nil, nil
	}
	if len(internalKey) < MinKeyLen {
		return nil, errors.New("grpcx: internal key missing or shorter than 16 bytes")
	}
	return grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		// Trace context, baggage and RED metrics on every call (GL-ADR-061).
		grpc.WithChainUnaryInterceptor(append([]grpc.UnaryClientInterceptor{obsgrpc.UnaryClient(obs.ServiceName(), addr)}, extra...)...),
		grpc.WithPerRPCCredentials(keyCreds{key: internalKey}),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: 30 * time.Second, Timeout: 10 * time.Second, PermitWithoutStream: true}),
	)
}
