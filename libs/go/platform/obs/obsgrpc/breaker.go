package obsgrpc

import (
	"context"
	"errors"

	"google.golang.org/grpc"
	grpccodes "google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// failure reports whether a gRPC status means the dependency is unhealthy.
// NotFound, PermissionDenied, InvalidArgument … are answers, not failures.
func failure(code grpccodes.Code) bool {
	switch code {
	case grpccodes.Unavailable, grpccodes.DeadlineExceeded, grpccodes.Internal,
		grpccodes.Unknown, grpccodes.ResourceExhausted, grpccodes.Unauthenticated:
		return true
	}
	return false
}

// UnaryClientBreaker runs every call through b. While b is open the call is
// not made and the caller gets codes.Unavailable, which internal clients map
// to "unavailable" (fail closed). Unauthenticated counts as a failure: a
// rotated internal key fails every call and should trip, not hammer.
func UnaryClientBreaker(b *obs.Breaker) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		err := b.Do(ctx, func(ctx context.Context) error {
			err := invoker(ctx, method, req, reply, cc, opts...)
			if err != nil && (ctx.Err() != nil || !failure(status.Code(err))) {
				return obs.Benign(err)
			}
			return err
		})
		if errors.Is(err, obs.ErrOpen) {
			return status.Error(grpccodes.Unavailable, err.Error())
		}
		return err
	}
}
