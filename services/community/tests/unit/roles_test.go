package unit_test

import (
	"context"
	"testing"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/createrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/deleterole"
	"github.com/devcldkai229/glitch/services/community/internal/application/grantrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/listroles"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/reorderroles"
	"github.com/devcldkai229/glitch/services/community/internal/application/revokerole"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

func TestPermissionSetCoversAndCanAssign(t *testing.T) {
	t.Parallel()
	actor := role.PermissionSet{}.With(role.BitViewChannel, role.BitManageRoles)
	extra := role.PermissionSet{}.With(role.BitAdministrator)
	if actor.Covers(extra) {
		t.Fatal("should not cover admin")
	}
	if !actor.Covers(role.PermissionSet{}.With(role.BitViewChannel)) {
		t.Fatal("should cover view")
	}
	if !role.CanAssignRoleBits(true, actor, extra, role.PermissionSet{}) {
		t.Fatal("owner exempt")
	}
	if role.CanAssignRoleBits(false, actor, extra, role.PermissionSet{}) {
		t.Fatal("non-owner F-014 deny")
	}
	if !role.CanAssignRoleBits(false, actor, role.PermissionSet{}.With(role.BitManageRoles), role.PermissionSet{}) {
		t.Fatal("subset allow")
	}
}

func TestListRolesMemberVsStranger(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	member := uuid.Must(uuid.NewV7())
	stranger := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "mem"): {ID: member, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "str"): {ID: stranger, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE", PolicyVersion: 3}
	repo.memberships[cid.String()+"|"+member.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.roleRows[cid] = []ports.RoleRow{{ID: uuid.Must(uuid.NewV7()), Name: "@everyone", IsDefault: true, Version: 1}}

	h := &listroles.Handler{Users: users, Repo: repo}
	out, err := h.Handle(context.Background(), listroles.Input{
		Issuer: testIssuer, Subject: "mem", CommunityID: cid,
	})
	if err != nil || len(out.Items) != 1 || out.ETag != "3" {
		t.Fatalf("member list=%+v err=%v", out, err)
	}
	_, err = h.Handle(context.Background(), listroles.Input{
		Issuer: testIssuer, Subject: "str", CommunityID: cid,
	})
	if err != apperrors.ErrNotFound {
		t.Fatalf("stranger want not found, got %v", err)
	}
}

func TestCreateRoleF014AndHierarchy(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	mod := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "mod"): {ID: mod, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE"}
	repo.memberships[cid.String()+"|"+mod.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.roles[cid] = []role.RoleBits{{Allow: role.PermissionSet{}.With(role.BitManageRoles, role.BitViewChannel)}}
	repo.priorities[cid.String()+"|"+mod.String()] = 10
	repo.roleRows[cid] = []ports.RoleRow{{ID: uuid.Must(uuid.NewV7()), Name: "@everyone", IsDefault: true, IsManaged: true, Version: 1}}

	h := &createrole.Handler{Users: users, Repo: repo}
	adminBits := role.AllBits
	_, err := h.Handle(context.Background(), createrole.Input{
		Issuer: testIssuer, Subject: "mod", CommunityID: cid, Name: "Bad",
		AllowBits: &adminBits,
	})
	if err != apperrors.ErrHierarchyViolation {
		t.Fatalf("F-014 want hierarchy, got %v", err)
	}

	pri := 15
	_, err = h.Handle(context.Background(), createrole.Input{
		Issuer: testIssuer, Subject: "mod", CommunityID: cid, Name: "TooHigh", Priority: &pri,
	})
	if err != apperrors.ErrHierarchyViolation {
		t.Fatalf("priority want hierarchy, got %v", err)
	}

	okPri := 5
	allow := role.PermissionSet{}.With(role.BitViewChannel)
	out, err := h.Handle(context.Background(), createrole.Input{
		Issuer: testIssuer, Subject: "mod", CommunityID: cid, Name: "Helper", Priority: &okPri, AllowBits: &allow,
	})
	if err != nil || out.Name != "Helper" || out.Priority != 5 {
		t.Fatalf("create=%+v err=%v", out, err)
	}
}

func TestDeleteEveryoneInvalid(t *testing.T) {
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
	everyone := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE"}
	repo.memberships[cid.String()+"|"+owner.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.roles[cid] = []role.RoleBits{{Allow: role.AllBits}}
	repo.roleRows[cid] = []ports.RoleRow{{
		ID: everyone, Name: "@everyone", IsDefault: true, IsManaged: true, Version: 1,
	}}

	h := &deleterole.Handler{Users: users, Repo: repo}
	err := h.Handle(context.Background(), deleterole.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, RoleID: everyone,
	})
	if err != apperrors.ErrInvalidState {
		t.Fatalf("want invalid state, got %v", err)
	}
}

func TestReorderVersionConflict(t *testing.T) {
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
	rid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE"}
	repo.memberships[cid.String()+"|"+owner.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.roles[cid] = []role.RoleBits{{Allow: role.AllBits}}
	repo.roleRows[cid] = []ports.RoleRow{
		{ID: uuid.Must(uuid.NewV7()), Name: "@everyone", IsDefault: true, IsManaged: true, Version: 1},
		{ID: rid, Name: "Mod", Priority: 10, Version: 2},
	}

	h := &reorderroles.Handler{Users: users, Repo: repo}
	err := h.Handle(context.Background(), reorderroles.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid,
		Items: []reorderroles.Item{{RoleID: rid, Priority: 20, ExpectedVersion: 1}},
	})
	if err != apperrors.ErrVersionConflict {
		t.Fatalf("want version conflict, got %v", err)
	}
}

func TestGrantRevokeAndInvalidEveryone(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	target := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "owner"): {ID: owner, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	everyone := uuid.Must(uuid.NewV7())
	modRole := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE"}
	repo.memberships[cid.String()+"|"+owner.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	tmid := uuid.Must(uuid.NewV7())
	repo.memberships[cid.String()+"|"+target.String()] = ports.MembershipProbe{ID: tmid, Status: "ACTIVE", Found: true}
	repo.roles[cid] = []role.RoleBits{{Allow: role.AllBits}}
	repo.priorities[cid.String()+"|"+target.String()] = 0
	repo.roleRows[cid] = []ports.RoleRow{
		{ID: everyone, Name: "@everyone", IsDefault: true, IsManaged: true, Version: 1},
		{ID: modRole, Name: "Mod", Priority: 5, AllowBits: role.PermissionSet{}.With(role.BitViewChannel), Version: 1},
	}

	gh := &grantrole.Handler{Users: users, Repo: repo}
	_, err := gh.Handle(context.Background(), grantrole.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: target, RoleID: everyone,
	})
	if err != apperrors.ErrInvalidState {
		t.Fatalf("grant everyone want invalid, got %v", err)
	}

	out, err := gh.Handle(context.Background(), grantrole.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: target, RoleID: modRole,
	})
	if err != nil || !out.Created {
		t.Fatalf("grant=%+v err=%v", out, err)
	}
	out, err = gh.Handle(context.Background(), grantrole.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: target, RoleID: modRole,
	})
	if err != nil || out.Created {
		t.Fatalf("idempotent grant created=%v err=%v", out.Created, err)
	}

	rh := &revokerole.Handler{Users: users, Repo: repo}
	if err := rh.Handle(context.Background(), revokerole.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: target, RoleID: modRole,
	}); err != nil {
		t.Fatal(err)
	}
	if err := rh.Handle(context.Background(), revokerole.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: target, RoleID: modRole,
	}); err != apperrors.ErrNotFound {
		t.Fatalf("second revoke want not found, got %v", err)
	}
}

func TestPatchRoleF014(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	mod := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "mod"): {ID: mod, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	rid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE"}
	repo.memberships[cid.String()+"|"+mod.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.roles[cid] = []role.RoleBits{{Allow: role.PermissionSet{}.With(role.BitManageRoles, role.BitViewChannel)}}
	repo.priorities[cid.String()+"|"+mod.String()] = 10
	repo.roleRows[cid] = []ports.RoleRow{
		{ID: uuid.Must(uuid.NewV7()), Name: "@everyone", IsDefault: true, IsManaged: true, Version: 1},
		{ID: rid, Name: "Helper", Priority: 5, AllowBits: role.PermissionSet{}.With(role.BitViewChannel), Version: 1},
	}

	h := &patchrole.Handler{Users: users, Repo: repo}
	_, err := h.Handle(context.Background(), patchrole.Input{
		Issuer: testIssuer, Subject: "mod", CommunityID: cid, RoleID: rid,
		ExpectedVersion: 1, SetAllow: true, AllowBits: role.AllBits,
	})
	if err != apperrors.ErrHierarchyViolation {
		t.Fatalf("F-014 patch want hierarchy, got %v", err)
	}
}

// A manager cannot pull a role that sits above its own top role under
// itself (security review 2026-12-06): the current priority is checked too.
func TestReorderCannotMoveRoleAboveActor(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	mgr := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "mgr"): {ID: mgr, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	admin := uuid.Must(uuid.NewV7())
	low := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE"}
	repo.memberships[cid.String()+"|"+mgr.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.roles[cid] = []role.RoleBits{{Allow: role.PermissionSet{}.With(role.BitViewChannel, role.BitManageRoles)}}
	repo.priorities[cid.String()+"|"+mgr.String()] = 10
	repo.roleRows[cid] = []ports.RoleRow{
		{ID: uuid.Must(uuid.NewV7()), Name: "@everyone", IsDefault: true, IsManaged: true, Version: 1},
		{ID: admin, Name: "Admin", Priority: 50, Version: 1},
		{ID: low, Name: "Helper", Priority: 3, Version: 1},
	}
	h := &reorderroles.Handler{Users: users, Repo: repo}
	err := h.Handle(context.Background(), reorderroles.Input{
		Issuer: testIssuer, Subject: "mgr", CommunityID: cid,
		Items: []reorderroles.Item{{RoleID: admin, Priority: 5, ExpectedVersion: 1}},
	})
	if err != apperrors.ErrHierarchyViolation {
		t.Fatalf("want hierarchy violation, got %v", err)
	}
	for _, r := range repo.roleRows[cid] {
		if r.ID == admin && r.Priority != 50 {
			t.Fatalf("admin role moved to %d", r.Priority)
		}
	}
	// A role below the actor may still move (below the actor).
	if err := h.Handle(context.Background(), reorderroles.Input{
		Issuer: testIssuer, Subject: "mgr", CommunityID: cid,
		Items: []reorderroles.Item{{RoleID: low, Priority: 7, ExpectedVersion: 1}},
	}); err != nil {
		t.Fatalf("moving a lower role: %v", err)
	}
}
