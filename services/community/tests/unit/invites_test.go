package unit_test

import (
	"context"
	"testing"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/createinvite"
	"github.com/devcldkai229/glitch/services/community/internal/application/listinvites"
	"github.com/devcldkai229/glitch/services/community/internal/application/previewinvite"
	"github.com/devcldkai229/glitch/services/community/internal/application/redeeminvite"
	"github.com/devcldkai229/glitch/services/community/internal/application/revokeinvite"
	"github.com/devcldkai229/glitch/services/community/internal/domain/invite"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

func TestCreateInviteAndPreviewRedeem(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	joiner := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "owner"):  {ID: owner, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "joiner"): {ID: joiner, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{
		ID: cid, OwnerUserID: owner, State: "ACTIVE", Name: "Lab", Slug: "lab",
		Visibility: "PRIVATE", JoinPolicy: "INVITE_ONLY", MemberCount: 1,
	}
	repo.memberships[cid.String()+"|"+owner.String()] = ports.MembershipProbe{
		ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true,
	}
	repo.roles[cid] = []role.RoleBits{{Allow: role.EveryoneDefaultAllow}}

	createH := &createinvite.Handler{Users: users, Repo: repo}
	out, err := createH.Handle(context.Background(), createinvite.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid,
	})
	if err != nil || out.Code == "" || out.Invite.CodePrefix == "" {
		t.Fatalf("create=%+v err=%v", out, err)
	}
	// Wire hash for memRepo lookup (CreateInvite stores hash key).
	hash := invite.HashCode(out.Code)
	repo.inviteHashes[fmtHex(hash)] = out.Invite.ID

	previewH := &previewinvite.Handler{Repo: repo}
	prev, err := previewH.Handle(context.Background(), previewinvite.Input{Code: out.Code})
	if err != nil || prev.Slug != "lab" || prev.RequireApproval {
		t.Fatalf("preview=%+v err=%v", prev, err)
	}

	redeemH := &redeeminvite.Handler{Users: users, Repo: repo}
	key := uuid.Must(uuid.NewV7())
	red, err := redeemH.Handle(context.Background(), redeeminvite.Input{
		Issuer: testIssuer, Subject: "joiner", Code: out.Code, IdempotencyKey: key,
	})
	if err != nil || red.Status != "ACTIVE" || !red.Created {
		t.Fatalf("redeem=%+v err=%v", red, err)
	}

	// Already ACTIVE → idempotent, no second consume.
	red2, err := redeemH.Handle(context.Background(), redeeminvite.Input{
		Issuer: testIssuer, Subject: "joiner", Code: out.Code, IdempotencyKey: uuid.Must(uuid.NewV7()),
	})
	if err != nil || red2.Created || red2.Status != "ACTIVE" {
		t.Fatalf("redeem again=%+v err=%v", red2, err)
	}
}

func TestCreateInviteForbiddenAndCap(t *testing.T) {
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
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE", MemberCount: 2}
	repo.memberships[cid.String()+"|"+member.String()] = ports.MembershipProbe{
		ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true,
	}
	// Member has view only — no CREATE_INVITE.
	repo.roles[cid] = []role.RoleBits{{Allow: role.PermissionSet{}.With(role.BitViewChannel)}}

	h := &createinvite.Handler{Users: users, Repo: repo}
	_, err := h.Handle(context.Background(), createinvite.Input{
		Issuer: testIssuer, Subject: "member", CommunityID: cid,
	})
	if err != apperrors.ErrForbidden {
		t.Fatalf("want FORBIDDEN, got %v", err)
	}

	// Cap: seed 25 active invites as owner.
	repo.roles[cid] = []role.RoleBits{{Allow: role.EveryoneDefaultAllow}}
	repo.memberships[cid.String()+"|"+owner.String()] = ports.MembershipProbe{
		ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true,
	}
	for i := 0; i < apperrors.MaxActiveInvitesPerCommunity; i++ {
		id := uuid.Must(uuid.NewV7())
		repo.invites[id] = ports.InviteRow{
			ID: id, CommunityID: cid, CreatedByUserID: owner, State: "ACTIVE", Version: 1,
		}
	}
	ownerH := &createinvite.Handler{Users: users, Repo: repo}
	_, err = ownerH.Handle(context.Background(), createinvite.Input{
		Issuer: testIssuer, Subject: "owner", CommunityID: cid,
	})
	if err != apperrors.ErrQuotaExceeded {
		t.Fatalf("want QUOTA_EXCEEDED, got %v", err)
	}
}

func TestRevokeInviteCreatorAndListFilter(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	creator := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "creator"): {ID: creator, Status: "ACTIVE"},
	}}
	repo := newMemRepo()
	cid := uuid.Must(uuid.NewV7())
	repo.headers[cid] = ports.CommunityHeader{ID: cid, OwnerUserID: owner, State: "ACTIVE", MemberCount: 2}
	repo.memberships[cid.String()+"|"+creator.String()] = ports.MembershipProbe{
		ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE", Found: true,
	}
	repo.roles[cid] = []role.RoleBits{{Allow: role.PermissionSet{}.With(role.BitCreateInvite, role.BitViewChannel)}}

	invID := uuid.Must(uuid.NewV7())
	repo.invites[invID] = ports.InviteRow{
		ID: invID, CommunityID: cid, CreatedByUserID: creator, State: "ACTIVE", Version: 1, CodePrefix: "Ab12",
	}
	otherID := uuid.Must(uuid.NewV7())
	repo.invites[otherID] = ports.InviteRow{
		ID: otherID, CommunityID: cid, CreatedByUserID: owner, State: "ACTIVE", Version: 1, CodePrefix: "Cd34",
	}

	listH := &listinvites.Handler{Users: users, Repo: repo}
	rows, err := listH.Handle(context.Background(), listinvites.Input{
		Issuer: testIssuer, Subject: "creator", CommunityID: cid,
	})
	if err != nil || len(rows) != 1 || rows[0].ID != invID {
		t.Fatalf("list own=%+v err=%v", rows, err)
	}

	revH := &revokeinvite.Handler{Users: users, Repo: repo}
	_, err = revH.Handle(context.Background(), revokeinvite.Input{
		Issuer: testIssuer, Subject: "creator", CommunityID: cid, InviteID: invID, ExpectedVersion: 1,
	})
	if err != nil {
		t.Fatalf("revoke own: %v", err)
	}
	_, err = revH.Handle(context.Background(), revokeinvite.Input{
		Issuer: testIssuer, Subject: "creator", CommunityID: cid, InviteID: otherID, ExpectedVersion: 1,
	})
	if err != apperrors.ErrForbidden {
		t.Fatalf("want FORBIDDEN on others invite, got %v", err)
	}
}

func fmtHex(b []byte) string {
	const hexdigits = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, v := range b {
		out[i*2] = hexdigits[v>>4]
		out[i*2+1] = hexdigits[v&0x0f]
	}
	return string(out)
}
