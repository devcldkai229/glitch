// Package grpcx dials internal gRPC services (GL-ADR-027): persistent
// HTTP/2 connections, per-call internal key in metadata, keepalive. The
// transport is plaintext inside the service network (same trust boundary as
// the internal REST routes); TLS is a deployment concern (see the ADR).
package grpcx

import (
	"context"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

// MetadataKey carries the internal key.
const MetadataKey = "x-glitch-internal-key"

type keyCreds struct{ key string }

func (k keyCreds) GetRequestMetadata(context.Context, ...string) (map[string]string, error) {
	return map[string]string{MetadataKey: k.key}, nil
}

func (keyCreds) RequireTransportSecurity() bool { return false }

// Dial returns a lazily connecting client connection, or nil when addr is
// empty (callers then use REST).
func Dial(addr, internalKey string) (*grpc.ClientConn, error) {
	if addr == "" {
		return nil, nil
	}
	return grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithPerRPCCredentials(keyCreds{key: internalKey}),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: 30 * time.Second, Timeout: 10 * time.Second, PermitWithoutStream: true}),
	)
}
