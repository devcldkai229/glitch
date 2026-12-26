package unit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/archivecategory"
	"github.com/devcldkai229/glitch/services/community/internal/application/archivechannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcategory"
	"github.com/devcldkai229/glitch/services/community/internal/application/createchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/deletechannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/deleteoverride"
	"github.com/devcldkai229/glitch/services/community/internal/application/getchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/listchannels"
	"github.com/devcldkai229/glitch/services/community/internal/application/listoverrides"
	"github.com/devcldkai229/glitch/services/community/internal/application/movechannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/putoverride"
	"github.com/devcldkai229/glitch/services/community/internal/domain/channel"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

func TestNormalizeSlugAndMidPosition(t *testing.T) {
	t.Parallel()
	s, err := channel.NormalizeSlug("Hello World")
	if err != nil || s != "hello-world" {
		t.Fatalf("slug=%q err=%v", s, err)
	}
	if _, err := channel.NormalizeSlug("bad!"); err == nil {
		t.Fatal("expected invalid slug")
	}
	mid, need := channel.MidPosition(1, 2)
	if mid != 1.5 || need {
		t.Fatalf("mid=%v need=%v", mid, need)
	}
	_, need = channel.MidPosition(1, 1+channel.PositionGapThreshold/2)
	if !need {
		t.Fatal("expected rebalance")
	}
}

func TestListChannelsStranger404(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	stranger := uuid.Must(uuid.NewV7())
	users := &stubUsers{id: stranger}
	h := &listchannels.Handler{Users: users, Repo: repo}
	_, err := h.Handle(context.Background(), listchannels.Input{
		Issuer: testIssuer, Subject: "s", CommunityID: cid,
	})
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestListChannelsOmitsPrivateWithoutOverride(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	member := uuid.Must(uuid.NewV7())
	mid := uuid.Must(uuid.NewV7())
	repo.memberships[cid.String()+"|"+member.String()] = ports.MembershipProbe{ID: mid, Status: "ACTIVE", Found: true}
	repo.evalRoles[cid] = []role.EvalRole{{
		ID: uuid.Must(uuid.NewV7()), Allow: role.EveryoneDefaultAllow, IsDefault: true, Priority: 0,
	}}
	repo.roles[cid] = []role.RoleBits{{Allow: role.EveryoneDefaultAllow}}

	privID := uuid.Must(uuid.NewV7())
	repo.channels[privID] = ports.ChannelDetail{
		ID: privID, CommunityID: cid, Name: "secret", Slug: "secret",
		ChannelType: "TEXT", Visibility: "PRIVATE", Position: 3000, State: "ACTIVE",
		PermissionVersion: 1, Version: 1,
	}

	h := &listchannels.Handler{Users: &stubUsers{id: member}, Repo: repo}
	out, err := h.Handle(context.Background(), listchannels.Input{
		Issuer: testIssuer, Subject: "s", CommunityID: cid,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range out.Channels {
		if ch.ID == privID {
			t.Fatal("private channel must be omitted without override")
		}
	}
}

func TestCreateCategoryPosition(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	h := &createcategory.Handler{Users: &stubUsers{id: owner}, Repo: repo}
	out, err := h.Handle(context.Background(), createcategory.Input{
		Issuer: testIssuer, Subject: "s", CommunityID: cid, Name: "Voice",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Position != 2048 {
		t.Fatalf("position=%v want 2048", out.Position)
	}
}

func TestMoveChannelVersionConflict(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	var chID uuid.UUID
	for id, ch := range repo.channels {
		if ch.CommunityID == cid && ch.Slug == "general" {
			chID = id
			break
		}
	}
	h := &movechannel.Handler{Users: &stubUsers{id: owner}, Repo: repo}
	_, err := h.Handle(context.Background(), movechannel.Input{
		Issuer: testIssuer, Subject: "s", ChannelID: chID, ExpectedVersion: 99,
		ClearCategory: true,
	})
	if !errors.Is(err, apperrors.ErrVersionConflict) {
		t.Fatalf("got %v", err)
	}
}

func TestCreateChannelSlugConflict(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	h := &createchannel.Handler{Users: &stubUsers{id: owner}, Repo: repo}
	slug := "general"
	_, err := h.Handle(context.Background(), createchannel.Input{
		Issuer: testIssuer, Subject: "s", CommunityID: cid,
		Name: "General 2", Slug: &slug, ChannelType: "TEXT",
	})
	if !errors.Is(err, apperrors.ErrSlugTaken) {
		t.Fatalf("got %v", err)
	}
}

func TestGetChannelWithoutViewNotFound(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	member := uuid.Must(uuid.NewV7())
	mid := uuid.Must(uuid.NewV7())
	repo.memberships[cid.String()+"|"+member.String()] = ports.MembershipProbe{ID: mid, Status: "ACTIVE", Found: true}
	// no VIEW_CHANNEL in roles
	repo.evalRoles[cid] = []role.EvalRole{{
		ID: uuid.Must(uuid.NewV7()), Allow: role.PermissionSet{}, IsDefault: true, Priority: 0,
	}}
	repo.roles[cid] = []role.RoleBits{{Allow: role.PermissionSet{}}}

	var chID uuid.UUID
	for id, ch := range repo.channels {
		if ch.CommunityID == cid && ch.Slug == "general" {
			chID = id
			break
		}
	}
	h := &getchannel.Handler{Users: &stubUsers{id: member}, Repo: repo}
	_, err := h.Handle(context.Background(), getchannel.Input{
		Issuer: testIssuer, Subject: "s", ChannelID: chID,
	})
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestPatchVisibilityBumpsPermissionVersion(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	var chID uuid.UUID
	var ver int64
	for id, ch := range repo.channels {
		if ch.CommunityID == cid && ch.Slug == "general" {
			chID = id
			ver = ch.Version
			break
		}
	}
	vis := "PRIVATE"
	h := &patchchannel.Handler{Users: &stubUsers{id: owner}, Repo: repo}
	out, err := h.Handle(context.Background(), patchchannel.Input{
		Issuer: testIssuer, Subject: "s", ChannelID: chID, ExpectedVersion: ver, Visibility: &vis,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.PermissionVersion != 2 {
		t.Fatalf("permission_version=%d", out.PermissionVersion)
	}
}

func TestArchiveCategoryNullsCategoryID(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	catID := repo.categories[cid][0].ID
	h := &archivecategory.Handler{Users: &stubUsers{id: owner}, Repo: repo}
	_, err := h.Handle(context.Background(), archivecategory.Input{
		Issuer: testIssuer, Subject: "s", CommunityID: cid, CategoryID: catID,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range repo.channels {
		if ch.CommunityID == cid && ch.CategoryID != nil {
			t.Fatal("expected category_id nulled")
		}
	}
	_, err = h.Handle(context.Background(), archivecategory.Input{
		Issuer: testIssuer, Subject: "s", CommunityID: cid, CategoryID: catID,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestArchiveChannelOCC(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	chID := findChannelSlug(t, repo, cid, "general")
	h := &archivechannel.Handler{Users: &stubUsers{id: owner}, Repo: repo}
	_, err := h.Handle(context.Background(), archivechannel.Input{
		Issuer: testIssuer, Subject: "s", ChannelID: chID, ExpectedVersion: 99,
	})
	if !errors.Is(err, apperrors.ErrVersionConflict) {
		t.Fatalf("got %v", err)
	}
}

func TestSoftDeleteHidesGet(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	chID := findChannelSlug(t, repo, cid, "general")
	ver := repo.channels[chID].Version
	dh := &deletechannel.Handler{Users: &stubUsers{id: owner}, Repo: repo}
	_, err := dh.Handle(context.Background(), deletechannel.Input{
		Issuer: testIssuer, Subject: "s", ChannelID: chID, ExpectedVersion: ver,
	})
	if err != nil {
		t.Fatal(err)
	}
	gh := &getchannel.Handler{Users: &stubUsers{id: owner}, Repo: repo}
	_, err = gh.Handle(context.Background(), getchannel.Input{
		Issuer: testIssuer, Subject: "s", ChannelID: chID,
	})
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestPutOverrideHierarchy(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	mod := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	chID := findChannelSlug(t, repo, cid, "general")
	mid := uuid.Must(uuid.NewV7())
	repo.memberships[cid.String()+"|"+mod.String()] = ports.MembershipProbe{ID: mid, Status: "ACTIVE", Found: true}
	repo.roles[cid] = []role.RoleBits{{Allow: role.PermissionSet{}.With(role.BitManageRoles, role.BitViewChannel)}}
	repo.evalRoles[cid] = []role.EvalRole{{Allow: role.PermissionSet{}.With(role.BitManageRoles, role.BitViewChannel), IsDefault: true}}
	repo.priorities[cid.String()+"|"+mod.String()] = 5
	highRole := uuid.Must(uuid.NewV7())
	repo.roleRows[cid] = append(repo.roleRows[cid], ports.RoleRow{
		ID: highRole, Name: "Admin", Priority: 10, Version: 1,
	})
	h := &putoverride.Handler{Users: &stubUsers{id: mod}, Repo: repo}
	_, err := h.Handle(context.Background(), putoverride.Input{
		Issuer: testIssuer, Subject: "s", ChannelID: chID,
		PrincipalType: "ROLE", PrincipalID: highRole,
		AllowBits: role.PermissionSet{}.With(role.BitViewChannel),
	})
	if !errors.Is(err, apperrors.ErrHierarchyViolation) {
		t.Fatalf("got %v", err)
	}
}

func TestPutOverrideMemberMustBeMembershipID(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	chID := findChannelSlug(t, repo, cid, "general")
	fakeUserAsPrincipal := uuid.Must(uuid.NewV7())
	h := &putoverride.Handler{Users: &stubUsers{id: owner}, Repo: repo}
	_, err := h.Handle(context.Background(), putoverride.Input{
		Issuer: testIssuer, Subject: "s", ChannelID: chID,
		PrincipalType: "MEMBER", PrincipalID: fakeUserAsPrincipal,
		AllowBits: role.PermissionSet{}.With(role.BitViewChannel),
	})
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("got %v want NotFound", err)
	}
}

func TestDeleteOverrideMissing(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	chID := findChannelSlug(t, repo, cid, "general")
	h := &deleteoverride.Handler{Users: &stubUsers{id: owner}, Repo: repo}
	err := h.Handle(context.Background(), deleteoverride.Input{
		Issuer: testIssuer, Subject: "s", ChannelID: chID,
		PrincipalType: "ROLE", PrincipalID: uuid.Must(uuid.NewV7()),
	})
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func findChannelSlug(t *testing.T, repo *memRepo, cid uuid.UUID, slug string) uuid.UUID {
	t.Helper()
	for id, ch := range repo.channels {
		if ch.CommunityID == cid && ch.Slug == slug {
			return id
		}
	}
	t.Fatalf("channel %s not found", slug)
	return uuid.Nil
}

func seedCommunity(t *testing.T, repo *memRepo, owner uuid.UUID) uuid.UUID {
	t.Helper()
	now := time.Now().UTC()
	cid := uuid.Must(uuid.NewV7())
	catID := uuid.Must(uuid.NewV7())
	_, err := repo.CreateCommunity(context.Background(), ports.CreateCommunityInput{
		ID: cid, OwnerUserID: owner, MembershipID: uuid.Must(uuid.NewV7()),
		RoleID: uuid.Must(uuid.NewV7()), CategoryID: catID,
		GeneralID: uuid.Must(uuid.NewV7()), AnnouncementsID: uuid.Must(uuid.NewV7()),
		Slug: "seed-" + cid.String()[:8], SlugNormalized: "seed-" + cid.String()[:8],
		Name: "Seed", Visibility: "PUBLIC", JoinPolicy: "OPEN",
		EveryoneAllow: role.EveryoneDefaultAllow,
		AuditID:       uuid.Must(uuid.NewV7()), OutboxCommunity: uuid.Must(uuid.NewV7()),
		OutboxGeneral: uuid.Must(uuid.NewV7()), OutboxAnnounce: uuid.Must(uuid.NewV7()),
		Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	return cid
}

type stubUsers struct{ id uuid.UUID }

func (s *stubUsers) Resolve(_ context.Context, _, _ string) (uuid.UUID, string, error) {
	return s.id, "ACTIVE", nil
}

var _ = postgres.ErrNotFound

// MEMBER overrides follow the moderation hierarchy (security review
// 2026-12-06): a manager cannot restrict a member ranked above itself.
func TestPutOverrideMemberHierarchy(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	mod := uuid.Must(uuid.NewV7())
	senior := uuid.Must(uuid.NewV7())
	junior := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	chID := findChannelSlug(t, repo, cid, "general")
	manage := role.PermissionSet{}.With(role.BitManageRoles, role.BitViewChannel, role.BitSendMessages)
	repo.roles[cid] = []role.RoleBits{{Allow: manage}}
	repo.evalRoles[cid] = []role.EvalRole{{Allow: manage, IsDefault: true}}
	seniorMID, juniorMID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	for u, mid := range map[uuid.UUID]uuid.UUID{mod: uuid.Must(uuid.NewV7()), senior: seniorMID, junior: juniorMID} {
		repo.memberships[cid.String()+"|"+u.String()] = ports.MembershipProbe{ID: mid, Status: "ACTIVE", Found: true}
	}
	repo.priorities[cid.String()+"|"+mod.String()] = 5
	repo.priorities[cid.String()+"|"+senior.String()] = 9
	repo.priorities[cid.String()+"|"+junior.String()] = 1
	h := &putoverride.Handler{Users: &stubUsers{id: mod}, Repo: repo}
	deny := role.PermissionSet{}.With(role.BitSendMessages)
	_, err := h.Handle(context.Background(), putoverride.Input{
		Issuer: testIssuer, Subject: "s", ChannelID: chID, PrincipalType: "MEMBER", PrincipalID: seniorMID, DenyBits: deny,
	})
	if !errors.Is(err, apperrors.ErrHierarchyViolation) {
		t.Fatalf("senior member: got %v", err)
	}
	if _, err := h.Handle(context.Background(), putoverride.Input{
		Issuer: testIssuer, Subject: "s", ChannelID: chID, PrincipalType: "MEMBER", PrincipalID: juniorMID, DenyBits: deny,
	}); err != nil {
		t.Fatalf("junior member: %v", err)
	}
}

// Channel management checks the caller's effective permissions on that
// channel: a manager who cannot see a channel gets 404, not 403.
func TestChannelManagementHiddenChannelIs404(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	owner := uuid.Must(uuid.NewV7())
	mod := uuid.Must(uuid.NewV7())
	cid := seedCommunity(t, repo, owner)
	chID := findChannelSlug(t, repo, cid, "general")
	manage := role.PermissionSet{}.With(role.BitManageRoles, role.BitManageChannels, role.BitViewChannel)
	repo.roles[cid] = []role.RoleBits{{Allow: manage}}
	repo.evalRoles[cid] = []role.EvalRole{{Allow: manage, IsDefault: true}}
	mid := uuid.Must(uuid.NewV7())
	repo.memberships[cid.String()+"|"+mod.String()] = ports.MembershipProbe{ID: mid, Status: "ACTIVE", Found: true}
	repo.priorities[cid.String()+"|"+mod.String()] = 5
	// The moderator is denied VIEW_CHANNEL on this channel.
	repo.treeOverrides[cid] = append(repo.treeOverrides[cid], ports.TreeOverrideRow{
		ChannelID: chID, PrincipalType: "MEMBER", PrincipalID: mid, Deny: role.PermissionSet{}.With(role.BitViewChannel),
	})
	lh := &listoverrides.Handler{Users: &stubUsers{id: mod}, Repo: repo}
	if _, err := lh.Handle(context.Background(), listoverrides.Input{Issuer: testIssuer, Subject: "s", ChannelID: chID}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("list overrides of a hidden channel: %v", err)
	}
	ph := &putoverride.Handler{Users: &stubUsers{id: mod}, Repo: repo}
	if _, err := ph.Handle(context.Background(), putoverride.Input{
		Issuer: testIssuer, Subject: "s", ChannelID: chID, PrincipalType: "MEMBER", PrincipalID: mid,
		AllowBits: role.PermissionSet{}.With(role.BitViewChannel),
	}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("self-unhide override: %v", err)
	}
}
