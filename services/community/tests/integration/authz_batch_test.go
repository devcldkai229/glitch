package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

type authzSeed struct {
	communityID, everyoneRoleID, generalID, announceID uuid.UUID
}

func seedAuthzCommunity(t *testing.T, repo *postgres.CommunityRepo, owner uuid.UUID, slug string) authzSeed {
	t.Helper()
	s := authzSeed{
		everyoneRoleID: uuid.Must(uuid.NewV7()), generalID: uuid.Must(uuid.NewV7()), announceID: uuid.Must(uuid.NewV7()),
	}
	created, err := repo.CreateCommunity(context.Background(), ports.CreateCommunityInput{
		ID: uuid.Must(uuid.NewV7()), OwnerUserID: owner,
		Slug: slug, SlugNormalized: slug, Name: slug, Visibility: "PUBLIC", JoinPolicy: "OPEN",
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        s.everyoneRoleID, MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: s.generalID, AnnouncementsID: s.announceID,
		AuditID: uuid.Must(uuid.NewV7()), OutboxCommunity: uuid.Must(uuid.NewV7()),
		OutboxGeneral: uuid.Must(uuid.NewV7()), OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	s.communityID = created.ID
	return s
}

func joinActive(t *testing.T, repo *postgres.CommunityRepo, communityID, userID uuid.UUID) uuid.UUID {
	t.Helper()
	membershipID := uuid.Must(uuid.NewV7())
	if _, err := repo.JoinCommunity(context.Background(), ports.JoinInput{
		CommunityID: communityID, UserID: userID, MembershipID: membershipID, TargetStatus: "ACTIVE",
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()), Now: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	return membershipID
}

func insertOverride(t *testing.T, db *sql.DB, communityID, channelID uuid.UUID, ptype string, principal uuid.UUID, allow, deny role.PermissionSet) {
	t.Helper()
	if _, err := db.Exec(`
		INSERT INTO community.channel_permission_overrides
		    (id, channel_id, community_id, principal_type, principal_id, allow_bits, deny_bits)
		VALUES ($1, $2, $3, $4, $5, $6::bit(128), $7::bit(128))`,
		uuid.Must(uuid.NewV7()), channelID, communityID, ptype, principal, allow.BitString(), deny.BitString()); err != nil {
		t.Fatal(err)
	}
}

// referenceDecision is the pre-batch #57 algorithm (GetChannelDetail + LoadAuthzSnapshot),
// used as the oracle that LoadAuthzBatch must match.
func referenceDecision(t *testing.T, repo *postgres.CommunityRepo, userID, channelID uuid.UUID, need []string) (bool, string) {
	t.Helper()
	ctx := context.Background()
	zero := role.PermissionSet{}.HexString()
	detail, err := repo.GetChannelDetail(ctx, channelID)
	if errors.Is(err, postgres.ErrNotFound) {
		return false, zero
	}
	if err != nil {
		t.Fatal(err)
	}
	snap, err := repo.LoadAuthzSnapshot(ctx, detail.CommunityID, userID, &channelID)
	if err != nil {
		t.Fatal(err)
	}
	if !snap.Found {
		return false, zero
	}
	bits, ok := role.EvaluateEffective(role.EffectiveInput{
		OwnerUserID: snap.OwnerUserID, UserID: userID, MembershipID: snap.MembershipID,
		MemberStatus: snap.MemberStatus, BannedUntil: snap.BannedUntil, MutedUntil: snap.MutedUntil,
		CommunityID: detail.CommunityID, CommunityState: snap.CommunityState,
		Roles: snap.Roles, Channel: snap.Channel, Overrides: snap.Overrides, Now: time.Now().UTC(),
	})
	if !ok {
		return false, zero
	}
	needBits, _ := role.ParsePermissionNames(need)
	return bits.Covers(needBits), bits.HexString()
}

func TestAuthzBatchMatchesSnapshotAndExplain(t *testing.T) {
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
	member := uuid.Must(uuid.NewV7())
	other := uuid.Must(uuid.NewV7())
	stranger := uuid.Must(uuid.NewV7())

	a := seedAuthzCommunity(t, repo, owner, "authz-batch-a")
	b := seedAuthzCommunity(t, repo, owner, "authz-batch-b")
	memberMembership := joinActive(t, repo, a.communityID, member)
	otherMembership := joinActive(t, repo, a.communityID, other)

	view := role.PermissionSet{}.With(role.BitViewChannel)
	send := role.PermissionSet{}.With(role.BitSendMessages)
	// @everyone cannot see announcements; member cannot send in general;
	// an override for another member must never reach the caller's batch.
	insertOverride(t, db, a.communityID, a.announceID, "ROLE", a.everyoneRoleID, role.PermissionSet{}, view)
	insertOverride(t, db, a.communityID, a.generalID, "MEMBER", memberMembership, role.PermissionSet{}, send)
	insertOverride(t, db, a.communityID, a.generalID, "MEMBER", otherMembership, send, role.PermissionSet{})

	missing := uuid.Must(uuid.NewV7())
	channels := []uuid.UUID{a.generalID, a.announceID, b.generalID, missing}
	single := &internalauthz.Handler{Repo: repo}

	t.Run("batch_equals_snapshot_oracle", func(t *testing.T) {
		for _, user := range []uuid.UUID{owner, member, other, stranger} {
			for _, need := range [][]string{{"VIEW_CHANNEL"}, {"SEND_MESSAGES"}} {
				for _, ch := range channels {
					got, err := single.Handle(ctx, internalauthz.Input{UserID: user, ChannelID: ch, Need: need})
					if err != nil {
						t.Fatal(err)
					}
					wantAllowed, wantBits := referenceDecision(t, repo, user, ch, need)
					if got.Allowed != wantAllowed || got.Bits != wantBits {
						t.Fatalf("user=%s ch=%s need=%v: got (%v,%s) want (%v,%s)", user, ch, need, got.Allowed, got.Bits, wantAllowed, wantBits)
					}
				}
			}
		}
	})

	t.Run("expected_decisions", func(t *testing.T) {
		batch := &internalauthz.BatchHandler{Repo: repo}
		out, err := batch.Handle(ctx, internalauthz.BatchInput{UserID: member, ChannelIDs: channels, Need: []string{"SEND_MESSAGES"}})
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range []bool{false, false, false, false} {
			if out.Items[i].Allowed != want {
				t.Fatalf("SEND item %d (%s) allowed=%v", i, channels[i], out.Items[i].Allowed)
			}
		}
		out, err = batch.Handle(ctx, internalauthz.BatchInput{UserID: member, ChannelIDs: channels})
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range []bool{true, false, false, false} {
			if out.Items[i].Allowed != want {
				t.Fatalf("VIEW item %d (%s) allowed=%v", i, channels[i], out.Items[i].Allowed)
			}
		}
	})

	t.Run("overrides_filtered_to_caller", func(t *testing.T) {
		loaded, err := repo.LoadAuthzBatch(ctx, member, channels)
		if err != nil {
			t.Fatal(err)
		}
		gen := loaded.Overrides[a.generalID]
		if len(gen) != 1 || gen[0].PrincipalID != memberMembership {
			t.Fatalf("general overrides must only contain the caller's MEMBER row: %+v", gen)
		}
		if len(loaded.Overrides[a.announceID]) != 1 {
			t.Fatalf("announce overrides: %+v", loaded.Overrides[a.announceID])
		}
		if _, ok := loaded.Communities[b.communityID]; ok {
			t.Fatal("non-member community must not be loaded")
		}
	})

	t.Run("explain_no_seq_scan", func(t *testing.T) {
		// Realistic cardinality: 400 more channels in B (schema-agnostic clone of one row),
		// so the planner prices id = ANY($1) like production instead of a 3-row table.
		if _, err := db.Exec(`
			INSERT INTO community.channels
			SELECT (jsonb_populate_record(NULL::community.channels, to_jsonb(c) || jsonb_build_object(
			        'id', gen_random_uuid(), 'slug', 'bulk-' || g, 'name', 'bulk-' || g, 'position', g * 1024))).*
			FROM community.channels c, generate_series(1, 400) g
			WHERE c.id = $1`, b.generalID); err != nil {
			t.Fatal(err)
		}
		for _, tbl := range []string{"communities", "community_memberships", "community_roles", "membership_role_grants", "channels", "channel_permission_overrides"} {
			if _, err := db.Exec(`ANALYZE community.` + tbl); err != nil {
				t.Fatal(err)
			}
		}
		ids := "{" + strings.Join([]string{a.generalID.String(), a.announceID.String(), b.generalID.String()}, ",") + "}"
		cases := []struct {
			name     string
			sql      string
			args     []any
			mustHave []string
		}{
			{"channels", postgres.AuthzBatchChannelsSQL, []any{ids}, []string{"channels_pkey"}},
			{"memberships", postgres.AuthzBatchMembershipsSQL, []any{ids, member}, nil},
			{"roles", postgres.AuthzBatchRolesSQL, []any{ids, member}, nil},
			{"overrides", postgres.AuthzBatchOverridesSQL, []any{ids, member}, []string{"uq_channel_permission_overrides_channel_principal"}},
			{"memberships_60", `SELECT m.community_id FROM community.community_memberships m
				JOIN community.communities c ON c.id = m.community_id
				WHERE m.user_id = $1 AND m.status = 'ACTIVE' AND c.deleted_at IS NULL
				ORDER BY m.joined_at DESC LIMIT 200`, []any{member}, []string{"idx_community_memberships_user_status_joined"}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				plan := explainNoSeqScan(t, db, tc.sql, tc.args...)
				for _, needle := range tc.mustHave {
					if !strings.Contains(plan, needle) {
						t.Fatalf("plan missing %q:\n%s", needle, plan)
					}
				}
				t.Logf("%s plan:\n%s", tc.name, plan)
			})
		}
	})
}

// explainNoSeqScan runs EXPLAIN (ANALYZE, BUFFERS) with seq scans disabled; a Seq Scan
// that survives means no index can serve the predicate.
func explainNoSeqScan(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, s := range []string{`SET LOCAL enable_seqscan = off`, `SET LOCAL enable_hashjoin = off`, `SET LOCAL enable_mergejoin = off`} {
		if _, err := tx.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := tx.Query(`EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT) `+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line)
		plan.WriteByte('\n')
	}
	text := plan.String()
	if strings.Contains(text, "Seq Scan") {
		t.Fatalf("unexpected Seq Scan:\n%s", text)
	}
	return text
}
