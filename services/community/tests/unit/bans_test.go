package unit_test

import (
	"context"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/banhistory"
	"github.com/devcldkai229/glitch/services/community/internal/application/banmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/listbans"
	"github.com/devcldkai229/glitch/services/community/internal/application/unbanmember"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

func TestBanNeverJoinedAndDoubleBan(t *testing.T) {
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
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE", MemberCount: 1}
	repo.memberships[cid.String()+"|"+owner.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.roles[cid] = []role.RoleBits{{Allow: role.AllBits}}

	h := &banmember.Handler{Users: users, Repo: repo}
	reason := "spam"
	out, err := h.Handle(context.Background(), banmember.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: target, Reason: &reason,
	})
	if err != nil || out.Status != "ACTIVE" || out.UserID != target {
		t.Fatalf("ban never-joined=%+v err=%v", out, err)
	}
	key := cid.String() + "|" + target.String()
	if mem := repo.memberships[key]; mem.Status != "BANNED" {
		t.Fatalf("membership status=%s", mem.Status)
	}

	_, err = h.Handle(context.Background(), banmember.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: target,
	})
	if err != apperrors.ErrAlreadyBanned {
		t.Fatalf("want ALREADY_BANNED, got %v", err)
	}
}

func TestBanSelfAndHierarchy(t *testing.T) {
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
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE", MemberCount: 3}
	for _, uid := range []uuid.UUID{owner, mod, target} {
		mid := uuid.Must(uuid.NewV7())
		key := cid.String() + "|" + uid.String()
		repo.memberships[key] = ports.MembershipProbe{ID: mid, Status: "ACTIVE", Found: true}
		repo.memberRows[key] = ports.MemberListRow{ID: mid, UserID: uid}
	}
	repo.roles[cid] = []role.RoleBits{{Allow: role.PermissionSet{}.With(role.BitBanMembers, role.BitViewChannel)}}
	repo.priorities[cid.String()+"|"+mod.String()] = 5
	repo.priorities[cid.String()+"|"+target.String()] = 10

	h := &banmember.Handler{Users: users, Repo: repo}
	_, err := h.Handle(context.Background(), banmember.Input{
		Issuer: testIssuer, Subject: "mod", CommunityID: cid, TargetUserID: mod,
	})
	if err != apperrors.ErrForbidden {
		t.Fatalf("ban self want forbidden, got %v", err)
	}

	_, err = h.Handle(context.Background(), banmember.Input{
		Issuer: testIssuer, Subject: "mod", CommunityID: cid, TargetUserID: owner,
	})
	if err != apperrors.ErrHierarchyViolation {
		t.Fatalf("ban owner want hierarchy, got %v", err)
	}

	_, err = h.Handle(context.Background(), banmember.Input{
		Issuer: testIssuer, Subject: "mod", CommunityID: cid, TargetUserID: target,
	})
	if err != apperrors.ErrHierarchyViolation {
		t.Fatalf("equal/higher target want hierarchy, got %v", err)
	}

	repo.priorities[cid.String()+"|"+target.String()] = 1
	out, err := h.Handle(context.Background(), banmember.Input{
		Issuer: testIssuer, Subject: "mod", CommunityID: cid, TargetUserID: target,
	})
	if err != nil || out.Status != "ACTIVE" {
		t.Fatalf("ban ok=%+v err=%v", out, err)
	}
	if repo.headers[cid].MemberCount != 2 {
		t.Fatalf("member_count after ban=%d", repo.headers[cid].MemberCount)
	}
}

func TestUnbanListHistory(t *testing.T) {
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
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE", MemberCount: 2}
	repo.memberships[cid.String()+"|"+owner.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	tkey := cid.String() + "|" + target.String()
	repo.memberships[tkey] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.memberRows[tkey] = ports.MemberListRow{ID: uuid.Must(uuid.NewV7()), UserID: target}
	repo.roles[cid] = []role.RoleBits{{Allow: role.AllBits}}

	banH := &banmember.Handler{Users: users, Repo: repo}
	dur := int64(3600)
	banned, err := banH.Handle(context.Background(), banmember.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: target,
		DurationSeconds: &dur,
	})
	if err != nil || banned.EndsAt == nil {
		t.Fatalf("temp ban=%+v err=%v", banned, err)
	}

	listH := &listbans.Handler{Users: users, Repo: repo}
	listed, err := listH.Handle(context.Background(), listbans.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, Limit: 50,
	})
	if err != nil || len(listed.Items) != 1 || listed.Items[0].UserID != target {
		t.Fatalf("list=%+v err=%v", listed, err)
	}

	histH := &banhistory.Handler{Users: users, Repo: repo}
	hist, err := histH.Handle(context.Background(), banhistory.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: target, Limit: 50,
	})
	if err != nil || len(hist.Items) != 1 || hist.Items[0].Status != "ACTIVE" {
		t.Fatalf("history=%+v err=%v", hist, err)
	}

	unbanH := &unbanmember.Handler{Users: users, Repo: repo}
	if err := unbanH.Handle(context.Background(), unbanmember.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: target,
	}); err != nil {
		t.Fatal(err)
	}
	if mem := repo.memberships[tkey]; mem.Status != "LEFT" {
		t.Fatalf("after unban status=%s", mem.Status)
	}
	if repo.headers[cid].MemberCount != 1 {
		t.Fatalf("unban must not bump count, got %d", repo.headers[cid].MemberCount)
	}

	listed, err = listH.Handle(context.Background(), listbans.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, Limit: 50,
	})
	if err != nil || len(listed.Items) != 0 {
		t.Fatalf("list after unban=%+v err=%v", listed, err)
	}

	hist, err = histH.Handle(context.Background(), banhistory.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: target, Limit: 50,
	})
	if err != nil || len(hist.Items) != 1 || hist.Items[0].Status != "REVOKED" {
		t.Fatalf("history after unban=%+v err=%v", hist, err)
	}

	if err := unbanH.Handle(context.Background(), unbanmember.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: target,
	}); err != apperrors.ErrNotFound {
		t.Fatalf("second unban want not found, got %v", err)
	}
}

func TestBanHistoryLazyExpire(t *testing.T) {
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
	repo.roles[cid] = []role.RoleBits{{Allow: role.AllBits}}

	past := time.Now().UTC().Add(-time.Hour)
	banID := uuid.Must(uuid.NewV7())
	key := cid.String() + "|" + target.String()
	repo.memberships[key] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "BANNED", Found: true}
	repo.banned[key] = true
	repo.banRecords = append(repo.banRecords, memBanRecord{
		CommunityID: cid,
		Row: ports.BanRecordRow{
			ID: banID, UserID: target, ActorUserID: owner,
			StartsAt: past.Add(-time.Hour), EndsAt: &past, Status: "ACTIVE", Version: 1,
		},
	})

	histH := &banhistory.Handler{Users: users, Repo: repo}
	hist, err := histH.Handle(context.Background(), banhistory.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid, TargetUserID: target, Limit: 50,
	})
	if err != nil || len(hist.Items) != 1 || hist.Items[0].Status != "EXPIRED" {
		t.Fatalf("lazy expire=%+v err=%v", hist, err)
	}
}
