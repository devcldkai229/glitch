package integration_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
)

// A PENDING join (join request) carries approver_user_ids in its member.joined
// event: the owner plus members whose roles grant MANAGE_MEMBERS, nobody else.
// ACTIVE joins carry no approvers.
func TestJoinRequestEventNamesApprovers(t *testing.T) {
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
	created, err := repo.CreateCommunity(ctx, ports.CreateCommunityInput{
		ID: uuid.Must(uuid.NewV7()), OwnerUserID: owner,
		Slug: "approval-club", SlugNormalized: "approval-club", Name: "Approval Club",
		Visibility: "PUBLIC", JoinPolicy: "APPROVAL",
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	join := func(user uuid.UUID, status string) (membershipID, outboxID uuid.UUID) {
		t.Helper()
		outboxID = uuid.Must(uuid.NewV7())
		out, err := repo.JoinCommunity(ctx, ports.JoinInput{
			CommunityID: created.ID, UserID: user, MembershipID: uuid.Must(uuid.NewV7()), TargetStatus: status,
			AuditID: uuid.Must(uuid.NewV7()), OutboxID: outboxID, Now: time.Now().UTC(),
		})
		if err != nil {
			t.Fatalf("join %s: %v", status, err)
		}
		return out.MembershipID, outboxID
	}

	mod, plain, requester := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	modMembership, activeOutbox := join(mod, "ACTIVE")
	join(plain, "ACTIVE")

	// A "Mods" role with MANAGE_MEMBERS, granted to mod only.
	roleID := uuid.Must(uuid.NewV7())
	allow := role.PermissionSet{}.With(role.BitManageMembers).BitString()
	deny := role.PermissionSet{}.BitString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO community.community_roles (id, community_id, name, priority, allow_bits, deny_bits, is_default, created_at, updated_at, version)
		VALUES ($1, $2, 'Mods', 10, $3::bit(128), $4::bit(128), false, now(), now(), 1)`, roleID, created.ID, allow, deny); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO community.membership_role_grants (id, community_id, membership_id, role_id, granted_by_user_id, granted_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, now(), now(), now())`, uuid.Must(uuid.NewV7()), created.ID, modMembership, roleID, owner); err != nil {
		t.Fatal(err)
	}

	_, pendingOutbox := join(requester, "PENDING")

	payload := func(eventID uuid.UUID) map[string]any {
		t.Helper()
		var raw []byte
		if err := db.QueryRowContext(ctx, `SELECT payload FROM community.outbox_events WHERE event_id = $1`, eventID).Scan(&raw); err != nil {
			t.Fatalf("outbox %s: %v", eventID, err)
		}
		var p map[string]any
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}

	got := payload(pendingOutbox)
	if got["status"] != "PENDING" {
		t.Fatalf("status=%v", got["status"])
	}
	var approvers []string
	for _, v := range got["approver_user_ids"].([]any) {
		approvers = append(approvers, v.(string))
	}
	want := []string{owner.String(), mod.String()}
	if !slices.Equal(approvers, want) {
		t.Fatalf("approvers=%v want %v (plain member %s must be excluded)", approvers, want, plain)
	}
	if _, has := payload(activeOutbox)["approver_user_ids"]; has {
		t.Fatal("ACTIVE join must not name approvers")
	}
}
