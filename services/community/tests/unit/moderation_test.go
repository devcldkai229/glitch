package unit_test

import (
	"context"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/kickmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchownnickname"
	"github.com/devcldkai229/glitch/services/community/internal/application/resolvejoinrequest"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

func TestPatchOwnNicknameOCCAndPerm(t *testing.T) {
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
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE"}
	mid := uuid.Must(uuid.NewV7())
	key := cid.String() + "|" + member.String()
	repo.memberships[key] = ports.MembershipProbe{ID: mid, Status: "ACTIVE", Found: true}
	repo.memberRows[key] = ports.MemberListRow{ID: mid, UserID: member}
	repo.memberVersions[key] = 1
	repo.roles[cid] = []role.RoleBits{{Allow: role.EveryoneDefaultAllow}}

	h := &patchownnickname.Handler{Users: users, Repo: repo}
	nick := "Neo"
	out, err := h.Handle(context.Background(), patchownnickname.Input{
		Issuer: testIssuer, Subject: "mem", CommunityID: cid,
		ExpectedVersion: 1, Nickname: &nick, SetNickname: true,
	})
	if err != nil || out.Nickname == nil || *out.Nickname != "Neo" || out.Version != 2 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	_, err = h.Handle(context.Background(), patchownnickname.Input{
		Issuer: testIssuer, Subject: "mem", CommunityID: cid,
		ExpectedVersion: 1, Nickname: &nick, SetNickname: true,
	})
	if err != apperrors.ErrVersionConflict {
		t.Fatalf("want version conflict, got %v", err)
	}

	repo.roles[cid] = []role.RoleBits{{Allow: role.PermissionSet{}}} // no CHANGE_NICKNAME
	repo.memberVersions[key] = 2
	_, err = h.Handle(context.Background(), patchownnickname.Input{
		Issuer: testIssuer, Subject: "mem", CommunityID: cid,
		ExpectedVersion: 2, Nickname: &nick, SetNickname: true,
	})
	if err != apperrors.ErrForbidden {
		t.Fatalf("want forbidden, got %v", err)
	}
}

func TestPatchMemberHierarchy(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	mod := uuid.Must(uuid.NewV7())
	target := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "mod"): {ID: mod, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE"}
	for _, uid := range []uuid.UUID{mod, target} {
		mid := uuid.Must(uuid.NewV7())
		key := cid.String() + "|" + uid.String()
		repo.memberships[key] = ports.MembershipProbe{ID: mid, Status: "ACTIVE", Found: true}
		repo.memberRows[key] = ports.MemberListRow{ID: mid, UserID: uid}
		repo.memberVersions[key] = 1
	}
	repo.roles[cid] = []role.RoleBits{{Allow: role.PermissionSet{}.With(role.BitManageNicknames, role.BitModerateMembers, role.BitViewChannel)}}
	repo.priorities[cid.String()+"|"+mod.String()] = 5
	repo.priorities[cid.String()+"|"+target.String()] = 5

	h := &patchmember.Handler{Users: users, Repo: repo}
	nick := "x"
	_, err := h.Handle(context.Background(), patchmember.Input{
		Issuer: testIssuer, Subject: "mod", CommunityID: cid, TargetUserID: target,
		ExpectedVersion: 1, SetNickname: true, Nickname: &nick,
	})
	if err != apperrors.ErrHierarchyViolation {
		t.Fatalf("want hierarchy, got %v", err)
	}

	repo.priorities[cid.String()+"|"+mod.String()] = 10
	out, err := h.Handle(context.Background(), patchmember.Input{
		Issuer: testIssuer, Subject: "mod", CommunityID: cid, TargetUserID: target,
		ExpectedVersion: 1, SetNickname: true, Nickname: &nick,
	})
	if err != nil || out.Nickname == nil {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestResolveJoinApproveReject(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	pending := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "owner"): {ID: owner, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE", MemberCount: 1}
	repo.memberships[cid.String()+"|"+owner.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.memberships[cid.String()+"|"+pending.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "PENDING", Found: true}
	repo.roles[cid] = []role.RoleBits{{Allow: role.AllBits}}

	h := &resolvejoinrequest.Handler{Users: users, Repo: repo}
	out, err := h.Handle(context.Background(), resolvejoinrequest.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: pending, Action: ports.ResolveJoinApprove,
	})
	if err != nil || out.Status != "ACTIVE" || out.MemberCount != 2 {
		t.Fatalf("approve=%+v err=%v", out, err)
	}

	pending2 := uuid.Must(uuid.NewV7())
	repo.memberships[cid.String()+"|"+pending2.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "PENDING", Found: true}
	out, err = h.Handle(context.Background(), resolvejoinrequest.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: pending2, Action: ports.ResolveJoinReject,
	})
	if err != nil || out.Status != "LEFT" {
		t.Fatalf("reject=%+v err=%v", out, err)
	}
}

func TestKickOwnerAndHierarchy(t *testing.T) {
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
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE", MemberCount: 2}
	for _, uid := range []uuid.UUID{owner, mod} {
		mid := uuid.Must(uuid.NewV7())
		key := cid.String() + "|" + uid.String()
		repo.memberships[key] = ports.MembershipProbe{ID: mid, Status: "ACTIVE", Found: true}
		repo.memberRows[key] = ports.MemberListRow{ID: mid, UserID: uid}
	}
	repo.roles[cid] = []role.RoleBits{{Allow: role.PermissionSet{}.With(role.BitKickMembers, role.BitViewChannel)}}
	repo.priorities[cid.String()+"|"+mod.String()] = 10

	h := &kickmember.Handler{Users: users, Repo: repo}
	err := h.Handle(context.Background(), kickmember.Input{
		Issuer: testIssuer, Subject: "mod", CommunityID: cid, TargetUserID: owner,
	})
	if err != apperrors.ErrHierarchyViolation {
		t.Fatalf("kick owner want hierarchy, got %v", err)
	}

	target := uuid.Must(uuid.NewV7())
	tkey := cid.String() + "|" + target.String()
	repo.memberships[tkey] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.memberRows[tkey] = ports.MemberListRow{ID: uuid.Must(uuid.NewV7()), UserID: target}
	repo.priorities[tkey] = 1
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE", MemberCount: 3}
	if err := h.Handle(context.Background(), kickmember.Input{
		Issuer: testIssuer, Subject: "mod", CommunityID: cid, TargetUserID: target,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestMuteEmitsTimedOutFlag(t *testing.T) {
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
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE"}
	repo.memberships[cid.String()+"|"+owner.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	tkey := cid.String() + "|" + target.String()
	repo.memberships[tkey] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.memberRows[tkey] = ports.MemberListRow{ID: uuid.Must(uuid.NewV7()), UserID: target}
	repo.memberVersions[tkey] = 1
	repo.roles[cid] = []role.RoleBits{{Allow: role.AllBits}}
	until := time.Now().UTC().Add(time.Hour)
	h := &patchmember.Handler{Users: users, Repo: repo}
	out, err := h.Handle(context.Background(), patchmember.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: target,
		ExpectedVersion: 1, SetMute: true, MutedUntil: &until,
	})
	if err != nil || out.MutedUntil == nil {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}
