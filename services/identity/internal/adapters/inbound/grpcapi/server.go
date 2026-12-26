// Package grpcapi serves Identity's internal user lookups over gRPC
// (GL-ADR-027): the same use cases as REST by-oidc and blocks/check.
// Callers authenticate with the internal key in metadata (constant-time);
// an empty server key refuses everything (fail closed).
package grpcapi

import (
	"context"
	"crypto/subtle"
	"errors"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/obsgrpc"
	"net"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/devcldkai229/glitch/services/identity/internal/application/checkblocks"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resolvebyoidc"
	identityv1 "github.com/devcldkai229/glitch/services/identity/internal/gen/identity/v1"
	"github.com/google/uuid"
)

// MetadataKey carries the internal key.
const MetadataKey = "x-glitch-internal-key"

// Server implements identityv1.UsersServiceServer.
type Server struct {
	identityv1.UnimplementedUsersServiceServer
	Resolve *resolvebyoidc.Handler
	Blocks  *checkblocks.Handler
}

// AuthInterceptor checks the internal key on every call.
func AuthInterceptor(expected string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if expected == "" {
			return nil, status.Error(codes.Unavailable, "internal API not configured")
		}
		md, _ := metadata.FromIncomingContext(ctx)
		got := md.Get(MetadataKey)
		if len(got) != 1 || subtle.ConstantTimeCompare([]byte(got[0]), []byte(expected)) != 1 {
			return nil, status.Error(codes.Unauthenticated, "invalid internal key")
		}
		return handler(ctx, req)
	}
}

// NewGRPCServer builds the server with auth, keepalive and size limits.
func NewGRPCServer(internalKey string, s *Server) *grpc.Server {
	g := grpc.NewServer(
		// Observability first (a refused call is traced and counted too), then auth.
		grpc.ChainUnaryInterceptor(obsgrpc.UnaryServer("identity"), AuthInterceptor(internalKey)),
		grpc.MaxRecvMsgSize(1<<20),
		grpc.KeepaliveParams(keepalive.ServerParameters{MaxConnectionIdle: 5 * time.Minute, Time: time.Minute}),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{MinTime: 20 * time.Second, PermitWithoutStream: true}),
	)
	identityv1.RegisterUsersServiceServer(g, s)
	return g
}

// Serve listens on addr until the server stops.
func Serve(g *grpc.Server, addr string) error {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	return g.Serve(l)
}

// ResolveByOIDC mirrors GET /internal/users/by-oidc.
func (s *Server) ResolveByOIDC(ctx context.Context, req *identityv1.ResolveByOIDCRequest) (*identityv1.ResolveByOIDCResponse, error) {
	r, err := s.Resolve.Handle(ctx, req.GetIssuer(), req.GetSubject())
	switch {
	case errors.Is(err, resolvebyoidc.ErrInvalidInput):
		return nil, status.Error(codes.InvalidArgument, "issuer and subject required")
	case errors.Is(err, resolvebyoidc.ErrNotFound):
		return nil, status.Error(codes.NotFound, "no profile")
	case err != nil:
		return nil, status.Error(codes.Internal, "internal error")
	}
	return &identityv1.ResolveByOIDCResponse{Id: r.ID.String(), Status: r.Status}, nil
}

// BlocksCheck mirrors POST /internal/users/blocks/check.
func (s *Server) BlocksCheck(ctx context.Context, req *identityv1.BlocksCheckRequest) (*identityv1.BlocksCheckResponse, error) {
	actor, err := uuid.Parse(req.GetActorId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "actor_id must be a UUID")
	}
	ids := make([]uuid.UUID, 0, len(req.GetUserIds()))
	for _, raw := range req.GetUserIds() {
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "user_ids must be UUIDs")
		}
		ids = append(ids, id)
	}
	r, err := s.Blocks.Handle(ctx, actor, ids)
	if errors.Is(err, checkblocks.ErrInvalidInput) {
		return nil, status.Error(codes.InvalidArgument, "invalid request")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "internal error")
	}
	out := &identityv1.BlocksCheckResponse{}
	for _, id := range r.BlockedBy {
		out.BlockedBy = append(out.BlockedBy, id.String())
	}
	for _, id := range r.Blocking {
		out.Blocking = append(out.Blocking, id.String())
	}
	return out, nil
}
