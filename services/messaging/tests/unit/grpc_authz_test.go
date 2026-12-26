package unit_test

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/communityclient"
	communityv1 "github.com/devcldkai229/glitch/services/messaging/internal/gen/community/v1"
)

type fakeAuthz struct {
	communityv1.UnimplementedAuthzServiceServer
	calls int
	fail  bool
}

func (f *fakeAuthz) Check(_ context.Context, r *communityv1.CheckRequest) (*communityv1.Decision, error) {
	f.calls++
	if f.fail {
		return nil, status.Error(codes.Unavailable, "down")
	}
	slow := int32(5)
	return &communityv1.Decision{ChannelId: r.GetChannelId(), Allowed: true, CommunityId: "01a08233-e564-7ae8-b2a1-000000000001",
		ChannelType: "TEXT", ChannelState: "ACTIVE", SlowmodeSeconds: &slow, TtlMs: 60_000}, nil
}

func (f *fakeAuthz) CheckBatch(_ context.Context, r *communityv1.CheckBatchRequest) (*communityv1.CheckBatchResponse, error) {
	f.calls++
	out := &communityv1.CheckBatchResponse{TtlMs: 60_000}
	for i, id := range r.GetChannelIds() {
		out.Items = append(out.Items, &communityv1.Decision{ChannelId: id, Allowed: i%2 == 0})
	}
	return out, nil
}

func TestAuthzClientOverGRPC(t *testing.T) {
	t.Parallel()
	fake := &fakeAuthz{}
	srv := grpc.NewServer()
	communityv1.RegisterAuthzServiceServer(srv, fake)
	lis := bufconn.Listen(1 << 20)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///buf",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	c := &communityclient.AuthzClient{BaseURL: "http://unused", InternalKey: "k", GRPC: communityv1.NewAuthzServiceClient(conn)}
	user, ch := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	res, err := c.Check(context.Background(), user, ch, []string{"SEND_MESSAGES"})
	if err != nil || !res.Allowed || res.SlowmodeSeconds == nil || *res.SlowmodeSeconds != 5 || res.ChannelType != "TEXT" {
		t.Fatalf("check: %+v %v", res, err)
	}
	if _, err := c.Check(context.Background(), user, ch, []string{"SEND_MESSAGES"}); err != nil || fake.calls != 1 {
		t.Fatalf("second check must hit the client cache (calls=%d)", fake.calls)
	}
	ids := []uuid.UUID{uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())}
	got, err := c.CheckBatch(context.Background(), user, ids, []string{"VIEW_CHANNEL"})
	if err != nil || !got[ids[0]] || got[ids[1]] {
		t.Fatalf("batch: %v %v", got, err)
	}
	// A Check after a batch on the same channel and need asks Community again:
	// a batch decision carries no community, state, slow mode or mute, so it
	// must never answer a Check (it once made a moderator's channel a 404).
	calls := fake.calls
	full, err := c.Check(context.Background(), user, ids[0], []string{"VIEW_CHANNEL"})
	if err != nil || fake.calls != calls+1 || full.ChannelType != "TEXT" || full.SlowmodeSeconds == nil || !full.Scoped() {
		t.Fatalf("check after batch must not reuse the batch decision: %+v calls=%d %v", full, fake.calls-calls, err)
	}
	fake.fail = true
	if _, err := c.Check(context.Background(), user, uuid.Must(uuid.NewV7()), []string{"SEND_MESSAGES"}); !errors.Is(err, communityclient.ErrUnavailable) {
		t.Fatalf("server down must fail closed: %v", err)
	}

	// With a breaker, Community down trips it: later checks fail at once
	// (no RPC) and still fail closed.
	c.Breaker = obs.NewBreaker("messaging-test", "community-"+uuid.NewString())
	for i := 0; i < 6; i++ {
		_, _ = c.Check(context.Background(), user, uuid.Must(uuid.NewV7()), []string{"SEND_MESSAGES"})
	}
	calls = fake.calls
	if _, err := c.Check(context.Background(), user, uuid.Must(uuid.NewV7()), []string{"SEND_MESSAGES"}); !errors.Is(err, communityclient.ErrUnavailable) || fake.calls != calls {
		t.Fatalf("open breaker: no RPC and fail closed (calls +%d): %v", fake.calls-calls, err)
	}
}
