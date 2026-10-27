package integration_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/domain/invite"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

func seedInviteCommunity(t *testing.T, repo *postgres.CommunityRepo, joinPolicy string) (communityID, owner, generalID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	owner = uuid.Must(uuid.NewV7())
	communityID = uuid.Must(uuid.NewV7())
	generalID = uuid.Must(uuid.NewV7())
	now := time.Now().UTC()
	_, err := repo.CreateCommunity(ctx, ports.CreateCommunityInput{
		ID: communityID, OwnerUserID: owner,
		Slug: "invite-" + communityID.String()[:8], SlugNormalized: "invite-" + communityID.String()[:8],
		Name: "Invite Lab", Visibility: "PRIVATE", JoinPolicy: joinPolicy,
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: generalID,
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: now,
	})
	if err != nil {
		t.Fatalf("seed community: %v", err)
	}
	return communityID, owner, generalID
}

func TestInviteCreatePreviewRedeemFlow(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	cid, owner, generalID := seedInviteCommunity(t, repo, "INVITE_ONLY")
	raw, hash, prefix, err := invite.GenerateCode()
	if err != nil {
		t.Fatal(err)
	}
	maxUses := 5
	inv, err := repo.CreateInvite(ctx, ports.CreateInviteInput{
		ID: uuid.Must(uuid.NewV7()), CommunityID: cid, CodeHash: hash, CodePrefix: prefix,
		CreatedByUserID: owner, ChannelID: &generalID, MaxUses: &maxUses, Now: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}
	if inv.CodePrefix != prefix {
		t.Fatalf("prefix=%s want %s", inv.CodePrefix, prefix)
	}

	prev, err := repo.GetInvitePreview(ctx, hash)
	if err != nil || prev.CommunityID != cid {
		t.Fatalf("preview=%+v err=%v", prev, err)
	}

	joiner := uuid.Must(uuid.NewV7())
	out, err := repo.RedeemInvite(ctx, ports.RedeemInviteInput{
		InviteID: inv.ID, CommunityID: cid, UserID: joiner,
		MembershipID: uuid.Must(uuid.NewV7()), IdempotencyKey: uuid.Must(uuid.NewV7()),
		RedemptionID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxID: uuid.Must(uuid.NewV7()), TargetStatus: "ACTIVE", Now: time.Now().UTC(),
	})
	if err != nil || out.Status != "ACTIVE" || !out.Created {
		t.Fatalf("redeem=%+v err=%v", out, err)
	}

	// Open join still forbidden path is use-case; redeem already-member via second redeem.
	out2, err := repo.RedeemInvite(ctx, ports.RedeemInviteInput{
		InviteID: inv.ID, CommunityID: cid, UserID: joiner,
		MembershipID: uuid.Must(uuid.NewV7()), IdempotencyKey: uuid.Must(uuid.NewV7()),
		RedemptionID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxID: uuid.Must(uuid.NewV7()), TargetStatus: "ACTIVE", Now: time.Now().UTC(),
	})
	if err != nil || out2.Created {
		t.Fatalf("second redeem should be idempotent: %+v err=%v", out2, err)
	}

	loaded, err := repo.GetInviteByCodeHash(ctx, invite.HashCode(raw))
	if err != nil || loaded.UsedCount != 1 {
		t.Fatalf("used_count=%d err=%v", loaded.UsedCount, err)
	}

	reds, err := repo.ListInviteRedemptions(ctx, cid, inv.ID, nil, 50)
	if err != nil || len(reds) != 1 {
		t.Fatalf("redemptions=%d err=%v", len(reds), err)
	}
}

func TestInviteConcurrentRedeemLastSlot(t *testing.T) {
	// F-015: max_uses=1, N concurrent redeemers → exactly one ACCEPTED membership create.
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	cid, owner, _ := seedInviteCommunity(t, repo, "INVITE_ONLY")
	_, hash, prefix, err := invite.GenerateCode()
	if err != nil {
		t.Fatal(err)
	}
	maxUses := 1
	inv, err := repo.CreateInvite(ctx, ports.CreateInviteInput{
		ID: uuid.Must(uuid.NewV7()), CommunityID: cid, CodeHash: hash, CodePrefix: prefix,
		CreatedByUserID: owner, MaxUses: &maxUses, Now: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}

	const n = 20
	var okCount, exhaustedCount atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			uid := uuid.Must(uuid.NewV7())
			_, err := repo.RedeemInvite(ctx, ports.RedeemInviteInput{
				InviteID: inv.ID, CommunityID: cid, UserID: uid,
				MembershipID: uuid.Must(uuid.NewV7()), IdempotencyKey: uuid.Must(uuid.NewV7()),
				RedemptionID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
				OutboxID: uuid.Must(uuid.NewV7()), TargetStatus: "ACTIVE", Now: time.Now().UTC(),
			})
			switch {
			case err == nil:
				okCount.Add(1)
			case errors.Is(err, postgres.ErrInviteExhausted), errors.Is(err, postgres.ErrInviteInvalid):
				exhaustedCount.Add(1)
			default:
				t.Errorf("unexpected: %v", err)
			}
		}()
	}
	wg.Wait()
	if okCount.Load() != 1 {
		t.Fatalf("want exactly 1 success, got ok=%d exhausted=%d", okCount.Load(), exhaustedCount.Load())
	}
	if okCount.Load()+exhaustedCount.Load() != n {
		t.Fatalf("ok+exhausted=%d want %d", okCount.Load()+exhaustedCount.Load(), n)
	}

	loaded, err := repo.GetInviteByID(ctx, cid, inv.ID)
	if err != nil || loaded.UsedCount != 1 {
		t.Fatalf("used_count=%d err=%v", loaded.UsedCount, err)
	}
}

func TestInviteRevokeAndPreviewInvalid(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	cid, owner, _ := seedInviteCommunity(t, repo, "OPEN")
	_, hash, prefix, err := invite.GenerateCode()
	if err != nil {
		t.Fatal(err)
	}
	inv, err := repo.CreateInvite(ctx, ports.CreateInviteInput{
		ID: uuid.Must(uuid.NewV7()), CommunityID: cid, CodeHash: hash, CodePrefix: prefix,
		CreatedByUserID: owner, Now: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = repo.RevokeInvite(ctx, ports.RevokeInviteInput{
		CommunityID: cid, InviteID: inv.ID, ExpectedVersion: inv.Version,
		ActorUserID: owner, Now: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = repo.GetInvitePreview(ctx, hash)
	if !errors.Is(err, postgres.ErrInviteInvalid) {
		t.Fatalf("want INVITE_INVALID after revoke, got %v", err)
	}
}
