package integration_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/inbound/grpcapi"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	communityv1 "github.com/devcldkai229/glitch/services/community/internal/gen/community/v1"
)

// randomKey returns a fresh internal key per test run (no literal keys in code).
func randomKey(t *testing.T) string {
	t.Helper()
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func TestGRPCAuthzMatchesUseCasesAndAuth(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	owner, member, stranger := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	s := seedAuthzCommunity(t, repo, owner, "grpc-lab")
	joinActive(t, repo, s.communityID, member)

	grpcKey := randomKey(t)
	check := &internalauthz.Handler{Repo: repo}
	srv := grpcapi.NewGRPCServer(grpcKey, &grpcapi.Server{
		Single: check, Batch: &internalauthz.BatchHandler{Repo: repo},
		Users: &internalauthz.UsersHandler{Repo: repo}, Community: &internalauthz.CommunityHandler{Repo: repo},
	})
	lis := bufconn.Listen(1 << 20)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := communityv1.NewAuthzServiceClient(conn)
	authed := metadata.AppendToOutgoingContext(context.Background(), grpcapi.MetadataKey, grpcKey)

	// Auth matrix.
	if _, err := client.Check(context.Background(), &communityv1.CheckRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("no key: %v", err)
	}
	bad := metadata.AppendToOutgoingContext(context.Background(), grpcapi.MetadataKey, "wrong")
	if _, err := client.Check(bad, &communityv1.CheckRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("wrong key: %v", err)
	}
	if _, err := client.Check(authed, &communityv1.CheckRequest{UserId: "nope", ChannelId: s.generalID.String()}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("bad id: %v", err)
	}

	// Same decisions as the use case REST calls.
	need := []string{"VIEW_CHANNEL", "SEND_MESSAGES"}
	for _, u := range []uuid.UUID{member, stranger, owner} {
		want, err := check.Handle(context.Background(), internalauthz.Input{UserID: u, ChannelID: s.generalID, Need: need})
		if err != nil {
			t.Fatal(err)
		}
		got, err := client.Check(authed, &communityv1.CheckRequest{UserId: u.String(), ChannelId: s.generalID.String(), Need: need})
		if err != nil {
			t.Fatal(err)
		}
		if got.GetAllowed() != want.Allowed || got.GetBits() != want.Bits || got.GetCommunityId() != want.CommunityID.String() || got.GetTtlMs() != int32(want.TTLMS) {
			t.Fatalf("user %s: grpc %+v vs use case %+v", u, got, want)
		}
	}
	batch, err := client.CheckBatch(authed, &communityv1.CheckBatchRequest{UserId: member.String(),
		ChannelIds: []string{s.generalID.String(), s.announceID.String()}, Need: []string{"VIEW_CHANNEL"}})
	if err != nil || len(batch.GetItems()) != 2 || !batch.GetItems()[0].GetAllowed() {
		t.Fatalf("batch: %v %v", batch, err)
	}
	users, err := client.CheckUsers(authed, &communityv1.CheckUsersRequest{ChannelId: s.generalID.String(),
		UserIds: []string{member.String(), stranger.String()}, Need: []string{"VIEW_CHANNEL"}})
	if err != nil || len(users.GetItems()) != 2 || !users.GetItems()[0].GetAllowed() || users.GetItems()[1].GetAllowed() {
		t.Fatalf("check-users: %v %v", users, err)
	}
	cc, err := client.CommunityCheck(authed, &communityv1.CommunityCheckRequest{UserId: owner.String(), CommunityId: s.communityID.String(), Need: []string{"MANAGE_COMMUNITY"}})
	if err != nil || !cc.GetAllowed() || !cc.GetIsOwner() {
		t.Fatalf("community-check: %v %v", cc, err)
	}

	// A server without a key refuses everything (fail closed).
	closed := grpcapi.NewGRPCServer("", &grpcapi.Server{Single: check})
	lis2 := bufconn.Listen(1 << 20)
	go func() { _ = closed.Serve(lis2) }()
	t.Cleanup(closed.Stop)
	conn2, _ := grpc.NewClient("passthrough:///bufnet2",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis2.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	t.Cleanup(func() { _ = conn2.Close() })
	if _, err := communityv1.NewAuthzServiceClient(conn2).Check(authed, &communityv1.CheckRequest{}); status.Code(err) != codes.Unavailable {
		t.Fatalf("unconfigured server: %v", err)
	}
}
