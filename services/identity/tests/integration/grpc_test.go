package integration_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/grpcapi"
	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/checkblocks"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resolvebyoidc"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	identityv1 "github.com/devcldkai229/glitch/services/identity/internal/gen/identity/v1"
)

func TestGRPCUsersResolveAndAuth(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	_, repo := migrateAndRepo(t, dsn)
	now := time.Now().UTC().Truncate(time.Microsecond)
	p := userprofile.Profile{ID: uuid.Must(uuid.NewV7()), OIDCIssuer: "https://cognito-idp.example.com/pool", OIDCSubject: "sub-g",
		Handle: "grpcuser", HandleNormalized: "grpcuser", DisplayName: "G", AvatarKind: userprofile.AvatarKindNone,
		Status: userprofile.UserStatusActive, ProfileVisibility: userprofile.VisibilityPublic, CreatedAt: now, UpdatedAt: now, Version: 1}
	seedProfile(t, repo, p)

	kb := make([]byte, 24)
	if _, err := rand.Read(kb); err != nil {
		t.Fatal(err)
	}
	key := hex.EncodeToString(kb)
	db, err := pgadapter.Open(context.Background(), pgadapter.OpenConfig{DatabaseURL: dsn, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	srv := grpcapi.NewGRPCServer(key, &grpcapi.Server{
		Resolve: &resolvebyoidc.Handler{Profiles: repo},
		Blocks:  &checkblocks.Handler{Blocks: pgadapter.NewBlockRepo(db)},
	})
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
	c := identityv1.NewUsersServiceClient(conn)
	ctx := metadata.AppendToOutgoingContext(context.Background(), grpcapi.MetadataKey, key)

	if _, err := c.ResolveByOIDC(context.Background(), &identityv1.ResolveByOIDCRequest{Issuer: p.OIDCIssuer, Subject: "sub-g"}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("no key: %v", err)
	}
	got, err := c.ResolveByOIDC(ctx, &identityv1.ResolveByOIDCRequest{Issuer: p.OIDCIssuer, Subject: "sub-g"})
	if err != nil || got.GetId() != p.ID.String() || got.GetStatus() != "ACTIVE" {
		t.Fatalf("resolve: %v %v", got, err)
	}
	if _, err := c.ResolveByOIDC(ctx, &identityv1.ResolveByOIDCRequest{Issuer: p.OIDCIssuer, Subject: "nobody"}); status.Code(err) != codes.NotFound {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := c.BlocksCheck(ctx, &identityv1.BlocksCheckRequest{ActorId: "x"}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("bad actor: %v", err)
	}
	if r, err := c.BlocksCheck(ctx, &identityv1.BlocksCheckRequest{ActorId: p.ID.String(), UserIds: []string{uuid.NewString()}}); err != nil || len(r.GetBlockedBy()) != 0 {
		t.Fatalf("blocks: %v %v", r, err)
	}
}
