package integration_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

func seedOwnedCommunity(t *testing.T, repo *postgres.CommunityRepo, owner uuid.UUID) (communityID, membershipID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	communityID = uuid.Must(uuid.NewV7())
	membershipID = uuid.Must(uuid.NewV7())
	now := time.Now().UTC()
	_, err := repo.CreateCommunity(ctx, ports.CreateCommunityInput{
		ID: communityID, OwnerUserID: owner,
		Slug: "own-" + communityID.String()[:8], SlugNormalized: "own-" + communityID.String()[:8],
		Name: "Ownership Lab", Visibility: "PRIVATE", JoinPolicy: "OPEN",
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: membershipID,
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: now,
	})
	if err != nil {
		t.Fatalf("seed community: %v", err)
	}
	return communityID, membershipID
}

func addActiveMember(t *testing.T, repo *postgres.CommunityRepo, communityID, userID uuid.UUID) {
	t.Helper()
	_, err := repo.JoinCommunity(context.Background(), ports.JoinInput{
		CommunityID: communityID, UserID: userID, MembershipID: uuid.Must(uuid.NewV7()),
		TargetStatus: "ACTIVE", AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("join: %v", err)
	}
}

func TestOwnershipTransferAcceptAndAudit(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	owner := uuid.Must(uuid.NewV7())
	recipient := uuid.Must(uuid.NewV7())
	cid, _ := seedOwnedCommunity(t, repo, owner)
	addActiveMember(t, repo, cid, recipient)

	now := time.Now().UTC()
	tr, err := repo.CreateOwnershipTransfer(ctx, ports.CreateOwnershipTransferInput{
		ID: uuid.Must(uuid.NewV7()), CommunityID: cid, FromUserID: owner, ToUserID: recipient,
		RequestID: uuid.Must(uuid.NewV7()), ReauthProofHash: []byte("proof"),
		ExpiresAt: now.Add(7 * 24 * time.Hour), Now: now,
	})
	if err != nil || tr.State != "PENDING" {
		t.Fatalf("create transfer=%+v err=%v", tr, err)
	}

	pending, err := repo.GetPendingOwnershipTransfer(ctx, cid)
	if err != nil || pending.ID != tr.ID {
		t.Fatalf("pending=%+v err=%v", pending, err)
	}

	_, err = repo.CreateOwnershipTransfer(ctx, ports.CreateOwnershipTransferInput{
		ID: uuid.Must(uuid.NewV7()), CommunityID: cid, FromUserID: owner, ToUserID: recipient,
		RequestID: uuid.Must(uuid.NewV7()), ReauthProofHash: []byte("proof2"),
		ExpiresAt: now.Add(7 * 24 * time.Hour), Now: now,
	})
	if !errors.Is(err, postgres.ErrTransferPending) {
		t.Fatalf("want TRANSFER_PENDING, got %v", err)
	}

	accepted, err := repo.AcceptOwnershipTransfer(ctx, ports.AcceptOwnershipTransferInput{
		TransferID: tr.ID, ExpectedVersion: tr.Version, ActorUserID: recipient,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()), Now: time.Now().UTC(),
	})
	if err != nil || accepted.Header.OwnerUserID != recipient {
		t.Fatalf("accept=%+v err=%v", accepted, err)
	}

	header, err := repo.GetHeaderByID(ctx, cid)
	if err != nil || header.OwnerUserID != recipient {
		t.Fatalf("header owner=%v err=%v", header.OwnerUserID, err)
	}

	audits, err := repo.ListAuditLog(ctx, cid, nil, nil, 50)
	if err != nil || len(audits) < 2 {
		t.Fatalf("audit len=%d err=%v", len(audits), err)
	}
	foundTransfer := false
	for _, a := range audits {
		if a.Action == "community.ownership_transferred" {
			foundTransfer = true
			break
		}
	}
	if !foundTransfer {
		t.Fatal("missing ownership_transferred audit row")
	}
}

func TestOwnershipTransferCancel(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	owner := uuid.Must(uuid.NewV7())
	recipient := uuid.Must(uuid.NewV7())
	cid, _ := seedOwnedCommunity(t, repo, owner)
	addActiveMember(t, repo, cid, recipient)

	now := time.Now().UTC()
	tr, err := repo.CreateOwnershipTransfer(ctx, ports.CreateOwnershipTransferInput{
		ID: uuid.Must(uuid.NewV7()), CommunityID: cid, FromUserID: owner, ToUserID: recipient,
		RequestID: uuid.Must(uuid.NewV7()), ReauthProofHash: []byte("proof"),
		ExpiresAt: now.Add(time.Hour), Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := repo.CancelOwnershipTransfer(ctx, ports.CancelOwnershipTransferInput{
		TransferID: tr.ID, CommunityID: cid, ExpectedVersion: tr.Version,
		ActorUserID: owner, Now: time.Now().UTC(),
	})
	if err != nil || cancelled.State != "CANCELLED" {
		t.Fatalf("cancel=%+v err=%v", cancelled, err)
	}
	_, err = repo.GetPendingOwnershipTransfer(ctx, cid)
	if !errors.Is(err, postgres.ErrNotFound) {
		t.Fatalf("want no pending after cancel, got %v", err)
	}
}

func TestOwnershipTransferConcurrentAccept(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	owner := uuid.Must(uuid.NewV7())
	recipient := uuid.Must(uuid.NewV7())
	cid, _ := seedOwnedCommunity(t, repo, owner)
	addActiveMember(t, repo, cid, recipient)

	now := time.Now().UTC()
	tr, err := repo.CreateOwnershipTransfer(ctx, ports.CreateOwnershipTransferInput{
		ID: uuid.Must(uuid.NewV7()), CommunityID: cid, FromUserID: owner, ToUserID: recipient,
		RequestID: uuid.Must(uuid.NewV7()), ReauthProofHash: []byte("proof"),
		ExpiresAt: now.Add(time.Hour), Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}

	var okCount, conflictCount atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := repo.AcceptOwnershipTransfer(ctx, ports.AcceptOwnershipTransferInput{
				TransferID: tr.ID, ExpectedVersion: tr.Version, ActorUserID: recipient,
				AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()), Now: time.Now().UTC(),
			})
			switch {
			case err == nil:
				okCount.Add(1)
			case errors.Is(err, postgres.ErrVersionConflict), errors.Is(err, postgres.ErrTransferInvalid):
				conflictCount.Add(1)
			default:
				t.Errorf("unexpected: %v", err)
			}
		}()
	}
	wg.Wait()
	if okCount.Load() != 1 {
		t.Fatalf("want 1 accept success, got ok=%d conflict=%d", okCount.Load(), conflictCount.Load())
	}
}
