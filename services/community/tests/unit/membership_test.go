package unit_test

import (
	"context"
	"testing"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/joincommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/leavecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/listmembers"
	"github.com/devcldkai229/glitch/services/community/internal/application/mypermissions"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

func TestJoinPolicies(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	joiner := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "joiner"): {ID: joiner, Status: "ACTIVE"},
	}}

	t.Run("open_active", func(t *testing.T) {
		repo := newMemRepo()
		cid := uuid.Must(uuid.NewV7())
		repo.headers[cid] = ports.CommunityHeader{
			ID: cid, OwnerUserID: owner, Slug: "open", JoinPolicy: "OPEN", State: "ACTIVE", MemberCount: 1,
		}
		h := &joincommunity.Handler{Users: users, Repo: repo}
		out, err := h.Handle(context.Background(), joincommunity.Input{
			Issuer: testIssuer, Subject: "joiner", CommunityID: cid,
		})
		if err != nil || out.Status != "ACTIVE" || !out.Created {
			t.Fatalf("out=%+v err=%v", out, err)
		}
	})

	t.Run("approval_pending", func(t *testing.T) {
		repo := newMemRepo()
		cid := uuid.Must(uuid.NewV7())
		repo.headers[cid] = ports.CommunityHeader{
			ID: cid, OwnerUserID: owner, Slug: "apr", JoinPolicy: "APPROVAL", State: "ACTIVE", MemberCount: 1,
		}
		h := &joincommunity.Handler{Users: users, Repo: repo}
		out, err := h.Handle(context.Background(), joincommunity.Input{
			Issuer: testIssuer, Subject: "joiner", CommunityID: cid,
		})
		if err != nil || out.Status != "PENDING" {
			t.Fatalf("out=%+v err=%v", out, err)
		}
	})

	t.Run("invite_only_forbidden", func(t *testing.T) {
		repo := newMemRepo()
		cid := uuid.Must(uuid.NewV7())
		repo.headers[cid] = ports.CommunityHeader{
			ID: cid, OwnerUserID: owner, Slug: "inv", JoinPolicy: "INVITE_ONLY", State: "ACTIVE", MemberCount: 1,
		}
		h := &joincommunity.Handler{Users: users, Repo: repo}
		_, err := h.Handle(context.Background(), joincommunity.Input{
			Issuer: testIssuer, Subject: "joiner", CommunityID: cid,
		})
		if err != apperrors.ErrForbidden {
			t.Fatalf("want forbidden, got %v", err)
		}
	})

	t.Run("private_without_invite_is_hidden", func(t *testing.T) {
		for _, policy := range []string{"OPEN", "APPROVAL", "INVITE_ONLY"} {
			repo := newMemRepo()
			cid := uuid.Must(uuid.NewV7())
			repo.headers[cid] = ports.CommunityHeader{
				ID: cid, OwnerUserID: owner, Slug: "priv", Visibility: "PRIVATE", JoinPolicy: policy, State: "ACTIVE", MemberCount: 1,
			}
			h := &joincommunity.Handler{Users: users, Repo: repo}
			_, err := h.Handle(context.Background(), joincommunity.Input{
				Issuer: testIssuer, Subject: "joiner", CommunityID: cid,
			})
			if err != apperrors.ErrNotFound {
				t.Fatalf("%s: want not found, got %v", policy, err)
			}
		}
	})

	t.Run("banned", func(t *testing.T) {
		repo := newMemRepo()
		cid := uuid.Must(uuid.NewV7())
		repo.headers[cid] = ports.CommunityHeader{
			ID: cid, OwnerUserID: owner, Slug: "ban", JoinPolicy: "OPEN", State: "ACTIVE", MemberCount: 1,
		}
		repo.banned[cid.String()+"|"+joiner.String()] = true
		h := &joincommunity.Handler{Users: users, Repo: repo}
		_, err := h.Handle(context.Background(), joincommunity.Input{
			Issuer: testIssuer, Subject: "joiner", CommunityID: cid,
		})
		if err != apperrors.ErrBanned {
			t.Fatalf("want banned, got %v", err)
		}
	})

	t.Run("full", func(t *testing.T) {
		repo := newMemRepo()
		cid := uuid.Must(uuid.NewV7())
		limit := 1
		repo.headers[cid] = ports.CommunityHeader{
			ID: cid, OwnerUserID: owner, Slug: "full", JoinPolicy: "OPEN", State: "ACTIVE",
			MemberCount: 1, MemberLimit: &limit,
		}
		h := &joincommunity.Handler{Users: users, Repo: repo}
		_, err := h.Handle(context.Background(), joincommunity.Input{
			Issuer: testIssuer, Subject: "joiner", CommunityID: cid,
		})
		if err != apperrors.ErrCommunityFull {
			t.Fatalf("want full, got %v", err)
		}
	})
}

func TestLeaveOwnerBlocked(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "owner"): {ID: owner, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{
		ID: cid, OwnerUserID: owner, Slug: "own", State: "ACTIVE", MemberCount: 1,
	}
	h := &leavecommunity.Handler{Users: users, Repo: repo}
	err := h.Handle(context.Background(), leavecommunity.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid,
	})
	if err != apperrors.ErrForbidden {
		t.Fatalf("want forbidden, got %v", err)
	}
}

func TestLeaveHappy(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	member := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "mem"): {ID: member, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{
		ID: cid, OwnerUserID: owner, Slug: "lv", State: "ACTIVE", MemberCount: 2,
	}
	mid := uuid.Must(uuid.NewV7())
	repo.memberships[cid.String()+"|"+member.String()] = ports.MembershipProbe{ID: mid, Status: "ACTIVE", Found: true}
	repo.memberRows[cid.String()+"|"+member.String()] = ports.MemberListRow{ID: mid, UserID: member}
	h := &leavecommunity.Handler{Users: users, Repo: repo}
	if err := h.Handle(context.Background(), leavecommunity.Input{
		Issuer: testIssuer, Subject: "mem", CommunityID: cid,
	}); err != nil {
		t.Fatal(err)
	}
	if repo.headers[cid].MemberCount != 1 {
		t.Fatalf("count=%d", repo.headers[cid].MemberCount)
	}
}

func TestListMembersRequiresMembership(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	stranger := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "str"): {ID: stranger, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{
		ID: cid, OwnerUserID: owner, Visibility: "PUBLIC", State: "ACTIVE",
	}
	h := &listmembers.Handler{Users: users, Repo: repo}
	_, err := h.Handle(context.Background(), listmembers.Input{
		Issuer: testIssuer, Subject: "str", CommunityID: cid,
	})
	if err != apperrors.ErrNotMember {
		t.Fatalf("want not member, got %v", err)
	}
}

func TestMyPermissionsMember(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	member := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "mem"): {ID: member, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	rid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{
		ID: cid, OwnerUserID: owner, State: "ACTIVE", PolicyVersion: 1,
	}
	mid := uuid.Must(uuid.NewV7())
	repo.memberships[cid.String()+"|"+member.String()] = ports.MembershipProbe{ID: mid, Status: "ACTIVE", Found: true}
	repo.evalRoles[cid] = []role.EvalRole{{ID: rid, Allow: role.EveryoneDefaultAllow, IsDefault: true}}
	h := &mypermissions.Handler{Users: users, Repo: repo}
	out, err := h.Handle(context.Background(), mypermissions.Input{
		Issuer: testIssuer, Subject: "mem", CommunityID: cid,
	})
	if err != nil || out.Permissions == "" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}
