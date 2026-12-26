package integration_test

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/google/uuid"
)

// A channel closed to one single member stops being quotable in public, and
// the community pager visits every live community once.
func TestMemberChannelsAndCommunityPager(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	owner := uuid.Must(uuid.NewV7())
	a := seedAuthzCommunity(t, repo, owner, "shared-a")
	b := seedAuthzCommunity(t, repo, owner, "shared-b")
	h := &internalauthz.MemberChannelsHandler{Repo: repo}

	ids, _, err := h.Handle(ctx, a.communityID, nil)
	if err != nil || !slices.Contains(ids, a.generalID) || !slices.Contains(ids, a.announceID) {
		t.Fatalf("open channels: %v %v", ids, err)
	}
	insertOverride(t, db, a.communityID, a.announceID, "MEMBER", uuid.Must(uuid.NewV7()),
		role.PermissionSet{}, role.PermissionSet{}.With(role.BitViewChannel))
	ids, _, err = h.Handle(ctx, a.communityID, nil)
	if err != nil || !slices.Equal(ids, []uuid.UUID{a.generalID}) {
		t.Fatalf("after one member was shut out: %v %v", ids, err)
	}
	if ids, _, err := h.Handle(ctx, uuid.Must(uuid.NewV7()), nil); err != nil || len(ids) != 0 {
		t.Fatalf("unknown community: %v %v", ids, err)
	}

	p := &internalauthz.CommunitiesHandler{Repo: repo}
	var all []uuid.UUID
	after := uuid.Nil
	for {
		page, err := p.Handle(ctx, after, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		all = append(all, page...)
		after = page[len(page)-1]
	}
	if len(all) != 2 || !slices.Contains(all, a.communityID) || !slices.Contains(all, b.communityID) {
		t.Fatalf("pager: %v", all)
	}
}
