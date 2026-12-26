// Package grpcapi serves Community's internal authorization over gRPC
// (GL-ADR-027): the same use cases as REST #57/#58/#64/#65, so both
// transports always decide the same way. Callers authenticate with the
// internal key in metadata (constant-time compare); an empty server key
// refuses everything (fail closed).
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

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	communityv1 "github.com/devcldkai229/glitch/services/community/internal/gen/community/v1"
	"github.com/google/uuid"
)

// MetadataKey carries the internal key (lower-case per gRPC metadata rules).
const MetadataKey = "x-glitch-internal-key"

// Server implements communityv1.AuthzServiceServer.
type Server struct {
	communityv1.UnimplementedAuthzServiceServer
	Single    *internalauthz.Handler
	Batch     *internalauthz.BatchHandler
	Users     *internalauthz.UsersHandler
	Community *internalauthz.CommunityHandler
	Readable  *internalauthz.ReadableHandler
	Channels  *internalauthz.ListChannelsHandler
	// MemberChannels: channels every member can read (public AI answers).
	MemberChannels *internalauthz.MemberChannelsHandler
	Communities    *internalauthz.CommunitiesHandler
}

// AuthInterceptor checks the internal key on every call.
func AuthInterceptor(expected string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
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
		grpc.ChainUnaryInterceptor(obsgrpc.UnaryServer("community"), AuthInterceptor(internalKey)),
		grpc.MaxRecvMsgSize(1<<20),
		grpc.KeepaliveParams(keepalive.ServerParameters{MaxConnectionIdle: 5 * time.Minute, Time: time.Minute}),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{MinTime: 20 * time.Second, PermitWithoutStream: true}),
	)
	communityv1.RegisterAuthzServiceServer(g, s)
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

func toStatus(err error) error {
	switch {
	case errors.Is(err, apperrors.ErrInvalidInput):
		return status.Error(codes.InvalidArgument, "invalid request")
	case errors.Is(err, apperrors.ErrNotFound):
		return status.Error(codes.NotFound, "not found")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	default:
		return status.Error(codes.Internal, "internal error")
	}
}

func parseID(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, status.Error(codes.InvalidArgument, "ids must be UUIDs")
	}
	return id, nil
}

func parseIDs(in []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, len(in))
	for i, s := range in {
		id, err := parseID(s)
		if err != nil {
			return nil, err
		}
		out[i] = id
	}
	return out, nil
}

func decision(r internalauthz.Result, ttl int) *communityv1.Decision {
	d := &communityv1.Decision{
		ChannelId: r.ChannelID.String(), Allowed: r.Allowed, Bits: r.Bits, Missing: r.Missing,
		CommunityId: r.CommunityID.String(), ChannelType: r.ChannelType, ChannelState: r.ChannelState,
		PolicyVersion: r.PolicyVersion, PermissionVersion: r.PermissionVersion, RolesVersion: r.RolesVersion,
		TtlMs: int32(ttl),
	}
	if r.SlowmodeSeconds != nil {
		v := int32(*r.SlowmodeSeconds)
		d.SlowmodeSeconds = &v
	}
	if r.MutedUntil != nil {
		v := r.MutedUntil.UnixMilli()
		d.MutedUntilUnixMs = &v
	}
	return d
}

// Check is #57.
func (s *Server) Check(ctx context.Context, req *communityv1.CheckRequest) (*communityv1.Decision, error) {
	user, err := parseID(req.GetUserId())
	if err != nil {
		return nil, err
	}
	ch, err := parseID(req.GetChannelId())
	if err != nil {
		return nil, err
	}
	r, err := s.Single.Handle(ctx, internalauthz.Input{UserID: user, ChannelID: ch, Need: req.GetNeed()})
	if err != nil {
		return nil, toStatus(err)
	}
	return decision(r, r.TTLMS), nil
}

// CheckBatch is #58.
func (s *Server) CheckBatch(ctx context.Context, req *communityv1.CheckBatchRequest) (*communityv1.CheckBatchResponse, error) {
	user, err := parseID(req.GetUserId())
	if err != nil {
		return nil, err
	}
	chs, err := parseIDs(req.GetChannelIds())
	if err != nil {
		return nil, err
	}
	r, err := s.Batch.Handle(ctx, internalauthz.BatchInput{UserID: user, ChannelIDs: chs, Need: req.GetNeed()})
	if err != nil {
		return nil, toStatus(err)
	}
	out := &communityv1.CheckBatchResponse{TtlMs: int32(r.TTLMS), Items: make([]*communityv1.Decision, len(r.Items))}
	for i, it := range r.Items {
		out.Items[i] = decision(it, r.TTLMS)
	}
	return out, nil
}

// CheckUsers is #64.
func (s *Server) CheckUsers(ctx context.Context, req *communityv1.CheckUsersRequest) (*communityv1.CheckUsersResponse, error) {
	ch, err := parseID(req.GetChannelId())
	if err != nil {
		return nil, err
	}
	users, err := parseIDs(req.GetUserIds())
	if err != nil {
		return nil, err
	}
	r, err := s.Users.Handle(ctx, internalauthz.UsersInput{ChannelID: ch, UserIDs: users, Need: req.GetNeed()})
	if err != nil {
		return nil, toStatus(err)
	}
	out := &communityv1.CheckUsersResponse{CommunityId: r.CommunityID.String(), TtlMs: int32(r.TTLMS)}
	for _, it := range r.Items {
		out.Items = append(out.Items, &communityv1.UserDecision{UserId: it.UserID.String(), Allowed: it.Allowed})
	}
	return out, nil
}

// CommunityCheck is #65.
func (s *Server) CommunityCheck(ctx context.Context, req *communityv1.CommunityCheckRequest) (*communityv1.CommunityCheckResponse, error) {
	user, err := parseID(req.GetUserId())
	if err != nil {
		return nil, err
	}
	cid, err := parseID(req.GetCommunityId())
	if err != nil {
		return nil, err
	}
	r, err := s.Community.Handle(ctx, internalauthz.CommunityInput{UserID: user, CommunityID: cid, Need: req.GetNeed()})
	if err != nil {
		return nil, toStatus(err)
	}
	return &communityv1.CommunityCheckResponse{
		Allowed: r.Allowed, IsOwner: r.IsOwner, MemberStatus: r.MemberStatus, Bits: r.Bits,
		Missing: r.Missing, PolicyVersion: r.PolicyVersion, TtlMs: int32(r.TTLMS),
	}, nil
}

func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

// ReadableChannels lists a user's readable channels in one community (Search ACL).
func (s *Server) ReadableChannels(ctx context.Context, req *communityv1.ReadableChannelsRequest) (*communityv1.ReadableChannelsResponse, error) {
	if s.Readable == nil {
		return nil, status.Error(codes.Unimplemented, "not configured")
	}
	user, err := parseID(req.GetUserId())
	if err != nil {
		return nil, err
	}
	cid, err := parseID(req.GetCommunityId())
	if err != nil {
		return nil, err
	}
	r, err := s.Readable.Handle(ctx, internalauthz.ReadableInput{UserID: user, CommunityID: cid, Need: req.GetNeed()})
	if err != nil {
		return nil, toStatus(err)
	}
	return &communityv1.ReadableChannelsResponse{
		ChannelIds: uuidStrings(r.ChannelIDs), PolicyVersion: r.PolicyVersion, TtlMs: int32(r.TTLMS),
		AiEnabled: r.AIEnabled, AiDisabledChannelIds: uuidStrings(r.AIDisabledChannels),
	}, nil
}

// ListChannels lists a community's live channels (service-level).
func (s *Server) ListChannels(ctx context.Context, req *communityv1.ListChannelsRequest) (*communityv1.ListChannelsResponse, error) {
	if s.Channels == nil {
		return nil, status.Error(codes.Unimplemented, "not configured")
	}
	cid, err := parseID(req.GetCommunityId())
	if err != nil {
		return nil, err
	}
	r, err := s.Channels.Handle(ctx, cid)
	if err != nil {
		return nil, toStatus(err)
	}
	out := &communityv1.ListChannelsResponse{
		CommunityState: r.CommunityState, AiEnabled: r.AI.Enabled,
		AiDisabledChannelIds: uuidStrings(r.AI.DisabledChannelIDs),
		Channels:             make([]*communityv1.ChannelRef, len(r.Channels)),
	}
	for i, c := range r.Channels {
		out.Channels[i] = &communityv1.ChannelRef{Id: c.ID.String(), State: c.State}
	}
	return out, nil
}

// MemberReadableChannels lists the channels every active member can read.
func (s *Server) MemberReadableChannels(ctx context.Context, req *communityv1.MemberReadableChannelsRequest) (*communityv1.MemberReadableChannelsResponse, error) {
	if s.MemberChannels == nil {
		return nil, status.Error(codes.Unimplemented, "not configured")
	}
	cid, err := parseID(req.GetCommunityId())
	if err != nil {
		return nil, err
	}
	ids, version, err := s.MemberChannels.Handle(ctx, cid, req.GetNeed())
	if err != nil {
		return nil, toStatus(err)
	}
	return &communityv1.MemberReadableChannelsResponse{ChannelIds: uuidStrings(ids), PolicyVersion: version}, nil
}

// ListCommunities pages live community ids.
func (s *Server) ListCommunities(ctx context.Context, req *communityv1.ListCommunitiesRequest) (*communityv1.ListCommunitiesResponse, error) {
	if s.Communities == nil {
		return nil, status.Error(codes.Unimplemented, "not configured")
	}
	after := uuid.Nil
	if req.GetAfterId() != "" {
		id, err := parseID(req.GetAfterId())
		if err != nil {
			return nil, err
		}
		after = id
	}
	ids, err := s.Communities.Handle(ctx, after, int(req.GetLimit()))
	if err != nil {
		return nil, toStatus(err)
	}
	return &communityv1.ListCommunitiesResponse{CommunityIds: uuidStrings(ids)}, nil
}
