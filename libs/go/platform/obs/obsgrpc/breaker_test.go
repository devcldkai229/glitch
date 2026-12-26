package obsgrpc

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	grpccodes "google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

func TestUnaryClientBreaker(t *testing.T) {
	calls := 0
	code := grpccodes.Unavailable
	invoker := func(context.Context, string, any, any, *grpc.ClientConn, ...grpc.CallOption) error {
		calls++
		return status.Error(code, "x")
	}
	ic := UnaryClientBreaker(obs.NewBreaker("test", "grpc-dep"))
	ctx := context.Background()

	code = grpccodes.NotFound // answers never trip
	for i := 0; i < 10; i++ {
		if c := status.Code(ic(ctx, "/m", nil, nil, nil, invoker)); c != grpccodes.NotFound {
			t.Fatalf("want NotFound, got %v", c)
		}
	}
	code = grpccodes.Unavailable
	for i := 0; i < 5; i++ {
		_ = ic(ctx, "/m", nil, nil, nil, invoker)
	}
	before := calls
	if c := status.Code(ic(ctx, "/m", nil, nil, nil, invoker)); c != grpccodes.Unavailable {
		t.Fatalf("open breaker: want Unavailable, got %v", c)
	}
	if calls != before {
		t.Fatal("open breaker must not invoke")
	}
}
