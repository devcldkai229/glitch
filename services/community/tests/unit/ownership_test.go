package unit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/acceptownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/cancelownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/createownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/getpendingownershiptransfer"
	"github.com/devcldkai229/glitch/services/community/internal/application/listauditlog"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

func TestCreateOwnershipTransferReauthAndOwner(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	member := uuid.Must(uuid.NewV7())
	other := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "owner"):  {ID: owner, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "member"): {ID: member, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE", MemberCount: 2}
	repo.memberships[cid.String()+"|"+owner.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.memberships[cid.String()+"|"+member.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.memberRows[cid.String()+"|"+member.String()] = ports.MemberListRow{ID: uuid.Must(uuid.NewV7()), UserID: member}
	repo.roles[cid] = []role.RoleBits{{Allow: role.EveryoneDefaultAllow}}
	repo.ownedCount[owner] = 1

	h := &createownershiptransfer.Handler{Users: users, Repo: repo}

	_, err := h.Handle(context.Background(), createownershiptransfer.Input{
		Issuer: testIssuer, Subject: "owner", AuthTime: time.Now().Add(-10 * time.Minute).Unix(),
		CommunityID: cid, ToUserID: member, IdempotencyKey: uuid.Must(uuid.NewV7()),
	})
	if err != apperrors.ErrReauthRequired {
		t.Fatalf("want REAUTH_REQUIRED, got %v", err)
	}

	_, err = h.Handle(context.Background(), createownershiptransfer.Input{
		Issuer: testIssuer, Subject: "member", AuthTime: time.Now().Unix(),
		CommunityID: cid, ToUserID: other, IdempotencyKey: uuid.Must(uuid.NewV7()),
	})
	if err != apperrors.ErrForbidden {
		t.Fatalf("want FORBIDDEN for non-owner, got %v", err)
	}

	out, err := h.Handle(context.Background(), createownershiptransfer.Input{
		Issuer: testIssuer, Subject: "owner", AuthTime: time.Now().Unix(),
		CommunityID: cid, ToUserID: member, IdempotencyKey: uuid.Must(uuid.NewV7()),
	})
	if err != nil || out.State != "PENDING" || out.ToUserID != member {
		t.Fatalf("create=%+v err=%v", out, err)
	}

	_, err = h.Handle(context.Background(), createownershiptransfer.Input{
		Issuer: testIssuer, Subject: "owner", AuthTime: time.Now().Unix(),
		CommunityID: cid, ToUserID: member, IdempotencyKey: uuid.Must(uuid.NewV7()),
	})
	if err != apperrors.ErrTransferPending {
		t.Fatalf("want TRANSFER_PENDING, got %v", err)
	}
}

func TestAcceptAndCancelOwnershipTransfer(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	recipient := uuid.Must(uuid.NewV7())
	stranger := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "owner"):     {ID: owner, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "recipient"): {ID: recipient, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "stranger"):  {ID: stranger, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE", MemberCount: 2, Version: 1}
	repo.memberships[cid.String()+"|"+recipient.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.memberRows[cid.String()+"|"+recipient.String()] = ports.MemberListRow{ID: uuid.Must(uuid.NewV7()), UserID: recipient}
	repo.ownedCount[owner] = 1

	tid := uuid.Must(uuid.NewV7())
	repo.transfers[tid] = ports.OwnershipTransferRow{
		ID: tid, CommunityID: cid, FromUserID: owner, ToUserID: recipient,
		State: "PENDING", ExpiresAt: time.Now().UTC().Add(24 * time.Hour), Version: 1,
		RequestID: uuid.Must(uuid.NewV7()), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}

	acceptH := &acceptownershiptransfer.Handler{Users: users, Repo: repo}
	_, err := acceptH.Handle(context.Background(), acceptownershiptransfer.Input{
		Issuer: testIssuer, Subject: "stranger", TransferID: tid, ExpectedVersion: 1,
	})
	if err != apperrors.ErrForbidden {
		t.Fatalf("want FORBIDDEN for wrong recipient, got %v", err)
	}

	// Reset for cancel path first on a fresh transfer.
	tid2 := uuid.Must(uuid.NewV7())
	repo.transfers[tid2] = ports.OwnershipTransferRow{
		ID: tid2, CommunityID: cid, FromUserID: owner, ToUserID: recipient,
		State: "PENDING", ExpiresAt: time.Now().UTC().Add(24 * time.Hour), Version: 1,
		RequestID: uuid.Must(uuid.NewV7()), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	cancelH := &cancelownershiptransfer.Handler{Users: users, Repo: repo}
	_, err = cancelH.Handle(context.Background(), cancelownershiptransfer.Input{
		Issuer: testIssuer, Subject: "recipient", TransferID: tid2, ExpectedVersion: 1,
	})
	if err != apperrors.ErrForbidden {
		t.Fatalf("want FORBIDDEN cancel by recipient, got %v", err)
	}
	cancelled, err := cancelH.Handle(context.Background(), cancelownershiptransfer.Input{
		Issuer: testIssuer, Subject: "owner", TransferID: tid2, ExpectedVersion: 1,
	})
	if err != nil || cancelled.State != "CANCELLED" {
		t.Fatalf("cancel=%+v err=%v", cancelled, err)
	}

	accepted, err := acceptH.Handle(context.Background(), acceptownershiptransfer.Input{
		Issuer: testIssuer, Subject: "recipient", TransferID: tid, ExpectedVersion: 1,
	})
	if err != nil || accepted.Header.OwnerUserID != recipient || accepted.Transfer.State != "ACCEPTED" {
		t.Fatalf("accept=%+v err=%v", accepted, err)
	}
}

func TestListAuditLogForbiddenWithoutBit(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	member := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "member"): {ID: member, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "owner"):  {ID: owner, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE"}
	repo.memberships[cid.String()+"|"+member.String()] = ports.MembershipProbe{ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true}
	repo.roles[cid] = []role.RoleBits{{Allow: role.PermissionSet{}.With(role.BitViewChannel)}}
	repo.auditLog = []ports.AuditLogRow{{
		ID: uuid.Must(uuid.NewV7()), CommunityID: cid, ResourceType: "COMMUNITY",
		ResourceID: cid, ActorUserID: owner, Action: "community.created", CreatedAt: time.Now().UTC(),
	}}

	h := &listauditlog.Handler{Users: users, Repo: repo}
	_, err := h.Handle(context.Background(), listauditlog.Input{
		Issuer: testIssuer, Subject: "member", CommunityID: cid,
	})
	if err != apperrors.ErrForbidden {
		t.Fatalf("want FORBIDDEN, got %v", err)
	}

	repo.roles[cid] = []role.RoleBits{{Allow: role.PermissionSet{}.With(role.BitViewAuditLog)}}
	rows, err := h.Handle(context.Background(), listauditlog.Input{
		Issuer: testIssuer, Subject: "member", CommunityID: cid,
	})
	if err != nil || len(rows) != 1 {
		t.Fatalf("list=%+v err=%v", rows, err)
	}
}

// No pending transfer: the owner learns "none" (200 null upstream); a member
// still gets 404, so the answer never reveals whether one is pending.
func TestGetPendingOwnershipTransferNoneForOwnerOnly(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	member := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "owner"):  {ID: owner, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "member"): {ID: member, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE", MemberCount: 2}
	h := &getpendingownershiptransfer.Handler{Users: users, Repo: repo}

	_, err := h.Handle(context.Background(), getpendingownershiptransfer.Input{Issuer: testIssuer, Subject: "owner", CommunityID: cid})
	if !errors.Is(err, getpendingownershiptransfer.ErrNonePending) {
		t.Fatalf("owner: want ErrNonePending, got %v", err)
	}
	_, err = h.Handle(context.Background(), getpendingownershiptransfer.Input{Issuer: testIssuer, Subject: "member", CommunityID: cid})
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("member: want ErrNotFound, got %v", err)
	}

	// With a pending transfer to someone else, the member is refused.
	other := uuid.Must(uuid.NewV7())
	trID := uuid.Must(uuid.NewV7())
	repo.transfers[trID] = ports.OwnershipTransferRow{ID: trID, CommunityID: cid, FromUserID: owner, ToUserID: other, State: "PENDING", ExpiresAt: time.Now().Add(time.Hour)}
	_, err = h.Handle(context.Background(), getpendingownershiptransfer.Input{Issuer: testIssuer, Subject: "member", CommunityID: cid})
	if !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatalf("member with pending transfer: want ErrForbidden, got %v", err)
	}
	if tr, err := h.Handle(context.Background(), getpendingownershiptransfer.Input{Issuer: testIssuer, Subject: "owner", CommunityID: cid}); err != nil || tr.ID != trID {
		t.Fatalf("owner: want the pending transfer, got %+v %v", tr, err)
	}
}
