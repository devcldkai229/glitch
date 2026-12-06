package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/devcldkai229/glitch/services/community/migrations"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func migrateCommunity(t *testing.T, dsn string) {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS community`); err != nil {
		t.Fatal(err)
	}
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("community.goose_db_version")
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("goose up: %v", err)
	}
}

func openRepo(t *testing.T, dsn string) *postgres.CommunityRepo {
	t.Helper()
	db, err := postgres.Open(context.Background(), postgres.OpenConfig{DatabaseURL: dsn, MaxConns: 8})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return postgres.NewCommunityRepo(db)
}

func TestCreateGetMeAndConcurrentSlug(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	owner := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()
	in := ports.CreateCommunityInput{
		ID: uuid.Must(uuid.NewV7()), OwnerUserID: owner,
		Slug: "alpha-lab", SlugNormalized: "alpha-lab", Name: "Alpha Lab",
		Visibility: "PUBLIC", JoinPolicy: "OPEN",
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: now,
	}
	created, err := repo.CreateCommunity(ctx, in)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	rows, err := repo.ListSidebar(ctx, owner)
	if err != nil || len(rows) != 1 || rows[0].ID != created.ID {
		t.Fatalf("sidebar=%+v err=%v", rows, err)
	}

	header, mem, roles, err := repo.GetHeaderBatch(ctx, created.ID.String(), true, owner)
	if err != nil || header.Slug != "alpha-lab" || !mem.Found || len(roles) == 0 {
		t.Fatalf("get batch header=%+v mem=%+v roles=%d err=%v", header, mem, len(roles), err)
	}

	// Concurrent same-slug creates: one wins, rest SLUG_TAKEN.
	var okCount, takenCount atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			uid := uuid.Must(uuid.NewV7())
			err := func() error {
				_, err := repo.CreateCommunity(ctx, ports.CreateCommunityInput{
					ID: uuid.Must(uuid.NewV7()), OwnerUserID: uid,
					Slug: "race-slug", SlugNormalized: "race-slug", Name: fmt.Sprintf("Race %d", i),
					Visibility: "PUBLIC", JoinPolicy: "OPEN",
					EveryoneAllow: role.EveryoneDefaultAllow,
					RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
					CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
					AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
					OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
					OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: time.Now().UTC(),
				})
				return err
			}()
			if err == nil {
				okCount.Add(1)
			} else if errors.Is(err, postgres.ErrSlugTaken) {
				takenCount.Add(1)
			} else {
				t.Errorf("unexpected: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if okCount.Load() != 1 || takenCount.Load() != 7 {
		t.Fatalf("race ok=%d taken=%d", okCount.Load(), takenCount.Load())
	}
}

func TestExplainHotPaths(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	owner := uuid.Must(uuid.NewV7())
	seedCommunities(t, db, owner, 400)
	if _, err := db.Exec(`ANALYZE community.communities`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ANALYZE community.community_memberships`); err != nil {
		t.Fatal(err)
	}

	var realID uuid.UUID
	if err := db.QueryRow(`SELECT id FROM community.communities WHERE owner_user_id = $1 LIMIT 1`, owner).Scan(&realID); err != nil {
		t.Fatal(err)
	}
	// Extra members so UNIQUE(community_id,user_id) beats the community_status prefix index.
	for i := 0; i < 80; i++ {
		memID := uuid.Must(uuid.NewV7())
		uid := uuid.Must(uuid.NewV7())
		if _, err := db.Exec(`
			INSERT INTO community.community_memberships (id, community_id, user_id, status, joined_at)
			VALUES ($1,$2,$3,'ACTIVE',now())`, memID, realID, uid); err != nil {
			t.Fatalf("seed extra member: %v", err)
		}
	}
	if _, err := db.Exec(`ANALYZE community.community_memberships`); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		sql      string
		args     []any
		mustHave []string
	}{
		{
			name:     "slug_availability",
			sql:      `EXPLAIN (FORMAT TEXT) SELECT 1 FROM community.communities WHERE slug_normalized = $1 AND deleted_at IS NULL`,
			args:     []any{"seed-0001"},
			mustHave: []string{"uq_communities_slug_active"},
		},
		{
			name:     "get_by_id",
			sql:      `EXPLAIN (FORMAT TEXT) SELECT id FROM community.communities WHERE id = $1 AND deleted_at IS NULL`,
			args:     []any{realID},
			mustHave: []string{"communities_pkey"},
		},
		{
			name:     "membership_probe",
			sql:      `EXPLAIN (FORMAT TEXT) SELECT id, status FROM community.community_memberships WHERE community_id = $1 AND user_id = $2`,
			args:     []any{realID, owner},
			mustHave: []string{"uq_community_memberships_community_user"},
		},
		{
			name: "sidebar",
			sql: `EXPLAIN (FORMAT TEXT)
				SELECT c.id FROM community.community_memberships m
				JOIN community.communities c ON c.id = m.community_id
				WHERE m.user_id = $1 AND m.status = 'ACTIVE' AND c.state = 'ACTIVE'
				ORDER BY m.joined_at DESC LIMIT 200`,
			args:     []any{owner},
			mustHave: []string{"idx_community_memberships_user_status_joined"},
		},
		{
			name:     "quota",
			sql:      `EXPLAIN (FORMAT TEXT) SELECT count(*) FROM community.communities WHERE owner_user_id = $1 AND deleted_at IS NULL`,
			args:     []any{owner},
			mustHave: []string{"idx_communities_owner"},
		},
		{
			name: "discover",
			sql: `EXPLAIN (FORMAT TEXT)
				SELECT id, slug, name, icon_object_key, member_count, created_at
				FROM community.communities
				WHERE visibility = 'PUBLIC' AND state = 'ACTIVE' AND deleted_at IS NULL
				ORDER BY created_at DESC, id DESC LIMIT 20`,
			args:     nil,
			mustHave: []string{"idx_communities_visibility_state_created"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			// Modest seed sizes can make seqscan/merge cheaper; force nested-loop index paths.
			if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(`SET LOCAL enable_mergejoin = off`); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(`SET LOCAL enable_hashjoin = off`); err != nil {
				t.Fatal(err)
			}
			rows, err := tx.Query(tc.sql, tc.args...)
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
			if !strings.Contains(text, "Index Scan") && !strings.Contains(text, "Index Only Scan") {
				t.Fatalf("expected Index Scan / Index Only Scan:\n%s", text)
			}
			for _, needle := range tc.mustHave {
				if !strings.Contains(text, needle) {
					t.Fatalf("plan missing %q:\n%s", needle, text)
				}
			}
			if strings.Contains(text, "Seq Scan") {
				t.Fatalf("unexpected Seq Scan:\n%s", text)
			}
		})
	}
}

func TestExplainAuthzSnapshot(t *testing.T) {
	// §5.2 Q1–Q4 plan nodes (FORMAT TEXT; modest seed — not ANALYZE 50K).
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	owner := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()
	generalID := uuid.Must(uuid.NewV7())
	created, err := repo.CreateCommunity(ctx, ports.CreateCommunityInput{
		ID: uuid.Must(uuid.NewV7()), OwnerUserID: owner,
		Slug: "authz-explain", SlugNormalized: "authz-explain", Name: "Authz Explain",
		Visibility: "PUBLIC", JoinPolicy: "OPEN",
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: generalID,
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Seed a few grants/overrides so join paths are realistic.
	for i := 0; i < 20; i++ {
		uid := uuid.Must(uuid.NewV7())
		if _, err := repo.JoinCommunity(ctx, ports.JoinInput{
			CommunityID: created.ID, UserID: uid, MembershipID: uuid.Must(uuid.NewV7()),
			TargetStatus: "ACTIVE", AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
			Now: time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`ANALYZE community.communities`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ANALYZE community.community_memberships`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ANALYZE community.community_roles`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ANALYZE community.channels`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ANALYZE community.channel_permission_overrides`); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name        string
		sql         string
		args        []any
		mustHave    []string
		mustHaveAny [][]string // at least one needle per group (planner may pick either index on small seed)
	}{
		{
			name: "q1_membership_community",
			sql: `EXPLAIN (FORMAT TEXT)
				SELECT m.id, m.status, m.banned_until, m.muted_until, m.roles_version,
				       c.owner_user_id, c.state, c.policy_version
				FROM community.community_memberships m
				JOIN community.communities c ON c.id = m.community_id
				WHERE m.community_id = $1 AND m.user_id = $2 AND c.deleted_at IS NULL`,
			args: []any{created.ID, owner},
			// Unique (community,user) or user-status index — both Index Scan; modest seed often picks the latter.
			mustHaveAny: [][]string{{
				"uq_community_memberships_community_user",
				"idx_community_memberships_user_status_joined",
			}},
		},
		{
			name: "q2_default_role",
			sql: `EXPLAIN (FORMAT TEXT)
				SELECT r.id, r.allow_bits, r.deny_bits, r.is_default, r.priority
				FROM community.community_roles r
				WHERE r.community_id = $1 AND r.is_default`,
			args:     []any{created.ID},
			mustHave: []string{"uq_community_roles_default"},
		},
		{
			name: "q2_granted_roles",
			sql: `EXPLAIN (FORMAT TEXT)
				SELECT r.id, r.allow_bits, r.deny_bits, r.is_default, r.priority
				FROM community.community_memberships m
				JOIN community.membership_role_grants g ON g.membership_id = m.id
				JOIN community.community_roles r ON r.id = g.role_id
				WHERE m.community_id = $1 AND m.user_id = $2
				  AND (g.expires_at IS NULL OR g.expires_at > now())`,
			args: []any{created.ID, owner},
			mustHaveAny: [][]string{{
				"uq_community_memberships_community_user",
				"idx_community_memberships_user_status_joined",
			}},
		},
		{
			name:     "q3_channel_pk",
			sql:      `EXPLAIN (FORMAT TEXT) SELECT id, community_id, visibility, state, channel_type, permission_version FROM community.channels WHERE id = $1`,
			args:     []any{generalID},
			mustHave: []string{"channels_pkey"},
		},
		{
			name:     "q4_overrides_by_channel",
			sql:      `EXPLAIN (FORMAT TEXT) SELECT principal_type, principal_id, allow_bits, deny_bits FROM community.channel_permission_overrides WHERE channel_id = $1`,
			args:     []any{generalID},
			mustHave: []string{"uq_channel_permission_overrides_channel_principal"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(`SET LOCAL enable_mergejoin = off`); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(`SET LOCAL enable_hashjoin = off`); err != nil {
				t.Fatal(err)
			}
			rows, err := tx.Query(tc.sql, tc.args...)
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
			if !strings.Contains(text, "Index Scan") && !strings.Contains(text, "Index Only Scan") {
				t.Fatalf("expected Index Scan / Index Only Scan:\n%s", text)
			}
			for _, needle := range tc.mustHave {
				if !strings.Contains(text, needle) {
					t.Fatalf("plan missing %q:\n%s", needle, text)
				}
			}
			for _, group := range tc.mustHaveAny {
				found := false
				for _, needle := range group {
					if strings.Contains(text, needle) {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("plan missing any of %v:\n%s", group, text)
				}
			}
			if strings.Contains(text, "Seq Scan") {
				t.Fatalf("unexpected Seq Scan:\n%s", text)
			}
		})
	}
}

func TestPreviewGuestTree(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	owner := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()
	in := ports.CreateCommunityInput{
		ID: uuid.Must(uuid.NewV7()), OwnerUserID: owner,
		Slug: "preview-lab", SlugNormalized: "preview-lab", Name: "Preview Lab",
		Visibility: "PUBLIC", JoinPolicy: "OPEN",
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: now,
	}
	if _, err := repo.CreateCommunity(ctx, in); err != nil {
		t.Fatal(err)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	staffID := uuid.Must(uuid.NewV7())
	_, err = db.Exec(`
		INSERT INTO community.channels (
			id, community_id, category_id, name, slug, channel_type, visibility, position, state
		) VALUES ($1,$2,$3,'staff','staff','TEXT','PRIVATE',3072,'ACTIVE')`,
		staffID, in.ID, in.CategoryID)
	if err != nil {
		t.Fatalf("insert private channel: %v", err)
	}

	data, err := repo.GetPreviewBatch(ctx, in.ID.String(), true)
	if err != nil {
		t.Fatal(err)
	}
	if data.Header.Slug != "preview-lab" || data.Everyone.ID == uuid.Nil {
		t.Fatalf("preview data=%+v", data)
	}
	base := data.Everyone.Allow.AndNot(data.Everyone.Deny)
	visible := 0
	for _, ch := range data.Channels {
		var allow, deny role.PermissionSet
		for _, o := range data.Overrides {
			if o.ChannelID == ch.ID {
				allow, deny = o.Allow, o.Deny
			}
		}
		if role.GuestCanViewChannel(base, ch.Visibility, allow, deny) {
			visible++
			if ch.Slug == "staff" {
				t.Fatal("private staff channel must not be guest-visible")
			}
		}
	}
	if visible < 2 {
		t.Fatalf("expected general+announcements visible, got %d", visible)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`SET LOCAL enable_mergejoin = off`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`SET LOCAL enable_hashjoin = off`); err != nil {
		t.Fatal(err)
	}
	explainCases := []struct {
		name, sql, index string
	}{
		{
			name:  "categories",
			sql:   `EXPLAIN (FORMAT TEXT) SELECT id, name, position FROM community.channel_categories WHERE community_id = $1 AND state = 'ACTIVE' ORDER BY position, id`,
			index: "idx_channel_categories_community_position",
		},
		{
			name:  "channels",
			sql:   `EXPLAIN (FORMAT TEXT) SELECT id FROM community.channels WHERE community_id = $1 AND state <> 'DELETED' ORDER BY category_id, position, id`,
			index: "idx_channels_community_category_position",
		},
	}
	for _, tc := range explainCases {
		rows, err := tx.Query(tc.sql, in.ID)
		if err != nil {
			t.Fatal(err)
		}
		var plan strings.Builder
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			plan.WriteString(line)
			plan.WriteByte('\n')
		}
		rows.Close()
		text := plan.String()
		if !strings.Contains(text, tc.index) {
			t.Fatalf("%s missing %s:\n%s", tc.name, tc.index, text)
		}
		if strings.Contains(text, "Seq Scan") {
			t.Fatalf("%s seq scan:\n%s", tc.name, text)
		}
	}
}

func TestModerationJoinRequestsApproveKick(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	owner := uuid.Must(uuid.NewV7())
	joiner := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()
	limit := 10
	in := ports.CreateCommunityInput{
		ID: uuid.Must(uuid.NewV7()), OwnerUserID: owner,
		Slug: "mod-lab", SlugNormalized: "mod-lab", Name: "Mod Lab",
		Visibility: "PUBLIC", JoinPolicy: "APPROVAL", MemberLimit: &limit,
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: now,
	}
	created, err := repo.CreateCommunity(ctx, in)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	pending, err := repo.JoinCommunity(ctx, ports.JoinInput{
		CommunityID: created.ID, UserID: joiner, MembershipID: uuid.Must(uuid.NewV7()),
		TargetStatus: "PENDING", AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(time.Second),
	})
	if err != nil || pending.Status != "PENDING" {
		t.Fatalf("join pending=%+v err=%v", pending, err)
	}

	reqs, err := repo.ListJoinRequests(ctx, created.ID, nil, 50)
	if err != nil || len(reqs) != 1 || reqs[0].UserID != joiner {
		t.Fatalf("requests=%+v err=%v", reqs, err)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	erows, err := tx.Query(`
		EXPLAIN (FORMAT TEXT)
		SELECT id, user_id, created_at
		FROM community.community_memberships
		WHERE community_id = $1 AND status = 'PENDING'
		ORDER BY created_at, id
		LIMIT 50`, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	var plan strings.Builder
	for erows.Next() {
		var line string
		if err := erows.Scan(&line); err != nil {
			erows.Close()
			t.Fatal(err)
		}
		plan.WriteString(line)
		plan.WriteByte('\n')
	}
	erows.Close()
	text := plan.String()
	if !strings.Contains(text, "idx_community_memberships_community_status_joined") {
		t.Fatalf("missing IX-1:\n%s", text)
	}
	if strings.Contains(text, "Seq Scan") {
		t.Fatalf("seq scan:\n%s", text)
	}
	_ = tx.Rollback()

	approved, err := repo.ResolveJoinRequest(ctx, ports.ResolveJoinInput{
		CommunityID: created.ID, UserID: joiner, Action: ports.ResolveJoinApprove,
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(2 * time.Second),
	})
	if err != nil || approved.Status != "ACTIVE" || approved.MemberCount != 2 {
		t.Fatalf("approve=%+v err=%v", approved, err)
	}

	nick := "Hero"
	card, err := repo.PatchMembership(ctx, ports.PatchMembershipInput{
		CommunityID: created.ID, UserID: joiner, ExpectedVersion: 2, // join pending bump + approve bump?
		Nickname: &nick, SetNickname: true, ActorUserID: joiner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()), Now: now.Add(3 * time.Second),
	})
	// Version after create=1 for owner; joiner membership: insert PENDING version=1, approve bumps to 2
	if err != nil {
		// retry with version from card load
		loaded, lerr := repo.GetMemberCard(ctx, created.ID, joiner)
		if lerr != nil {
			t.Fatalf("patch err=%v load=%v", err, lerr)
		}
		card, err = repo.PatchMembership(ctx, ports.PatchMembershipInput{
			CommunityID: created.ID, UserID: joiner, ExpectedVersion: loaded.Version,
			Nickname: &nick, SetNickname: true, ActorUserID: joiner,
			AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()), Now: now.Add(3 * time.Second),
		})
	}
	if err != nil || card.Nickname == nil || *card.Nickname != "Hero" {
		t.Fatalf("nick=%+v err=%v", card, err)
	}

	if err := repo.KickMember(ctx, ports.KickMemberInput{
		CommunityID: created.ID, UserID: joiner, ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(4 * time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	header, err := repo.GetHeaderByID(ctx, created.ID)
	if err != nil || header.MemberCount != 1 {
		t.Fatalf("after kick count=%d err=%v", header.MemberCount, err)
	}

	var kicked int
	if err := db.QueryRow(`SELECT count(*) FROM community.outbox_events WHERE event_type = 'member.kicked'`).Scan(&kicked); err != nil || kicked < 1 {
		t.Fatalf("kicked outbox=%d err=%v", kicked, err)
	}

	// Reject path
	rej := uuid.Must(uuid.NewV7())
	_, err = repo.JoinCommunity(ctx, ports.JoinInput{
		CommunityID: created.ID, UserID: rej, MembershipID: uuid.Must(uuid.NewV7()),
		TargetStatus: "PENDING", AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(5 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	rejected, err := repo.ResolveJoinRequest(ctx, ports.ResolveJoinInput{
		CommunityID: created.ID, UserID: rej, Action: ports.ResolveJoinReject,
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(6 * time.Second),
	})
	if err != nil || rejected.Status != "LEFT" {
		t.Fatalf("reject=%+v err=%v", rejected, err)
	}
}

func TestMembershipJoinLeaveList(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	owner := uuid.Must(uuid.NewV7())
	joiner := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()
	in := ports.CreateCommunityInput{
		ID: uuid.Must(uuid.NewV7()), OwnerUserID: owner,
		Slug: "members-lab", SlugNormalized: "members-lab", Name: "Members Lab",
		Visibility: "PUBLIC", JoinPolicy: "OPEN",
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: now,
	}
	created, err := repo.CreateCommunity(ctx, in)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	joined, err := repo.JoinCommunity(ctx, ports.JoinInput{
		CommunityID: created.ID, UserID: joiner, MembershipID: uuid.Must(uuid.NewV7()),
		TargetStatus: "ACTIVE", AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(time.Second),
	})
	if err != nil || joined.Status != "ACTIVE" || joined.MemberCount != 2 {
		t.Fatalf("join=%+v err=%v", joined, err)
	}

	// Idempotent re-join
	again, err := repo.JoinCommunity(ctx, ports.JoinInput{
		CommunityID: created.ID, UserID: joiner, MembershipID: uuid.Must(uuid.NewV7()),
		TargetStatus: "ACTIVE", AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(2 * time.Second),
	})
	if err != nil || again.Created || again.MemberCount != 2 {
		t.Fatalf("rejoin=%+v err=%v", again, err)
	}

	members, err := repo.ListMembers(ctx, created.ID, nil, 50)
	if err != nil || len(members) != 2 {
		t.Fatalf("list=%+v err=%v", members, err)
	}
	card, err := repo.GetMemberCard(ctx, created.ID, joiner)
	if err != nil || card.UserID != joiner {
		t.Fatalf("card=%+v err=%v", card, err)
	}

	snap, err := repo.LoadAuthzSnapshot(ctx, created.ID, joiner, &in.GeneralID)
	if err != nil || !snap.Found || snap.Channel == nil {
		t.Fatalf("authz=%+v err=%v", snap, err)
	}

	if err := repo.LeaveCommunity(ctx, ports.LeaveInput{
		CommunityID: created.ID, UserID: joiner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(3 * time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	header, err := repo.GetHeaderByID(ctx, created.ID)
	if err != nil || header.MemberCount != 1 {
		t.Fatalf("after leave count=%d err=%v", header.MemberCount, err)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var types []string
	rows, err := db.Query(`SELECT event_type FROM community.outbox_events WHERE event_type LIKE 'member.%' ORDER BY created_at`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var et string
		if err := rows.Scan(&et); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		types = append(types, et)
	}
	rows.Close()
	if len(types) < 2 || types[0] != "member.joined" || types[len(types)-1] != "member.left" {
		t.Fatalf("outbox member events=%v", types)
	}

	// IX-1 EXPLAIN
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	explainRows, err := tx.Query(`
		EXPLAIN (FORMAT TEXT)
		SELECT id, user_id, nickname, joined_at, muted_until
		FROM community.community_memberships
		WHERE community_id = $1 AND status = 'ACTIVE' AND joined_at IS NOT NULL
		ORDER BY joined_at, id
		LIMIT 50`, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	var plan strings.Builder
	for explainRows.Next() {
		var line string
		if err := explainRows.Scan(&line); err != nil {
			explainRows.Close()
			t.Fatal(err)
		}
		plan.WriteString(line)
		plan.WriteByte('\n')
	}
	explainRows.Close()
	text := plan.String()
	if !strings.Contains(text, "idx_community_memberships_community_status_joined") {
		t.Fatalf("missing IX-1:\n%s", text)
	}
	if strings.Contains(text, "Seq Scan") || strings.Contains(text, "Sort") {
		t.Fatalf("unexpected plan:\n%s", text)
	}

	// Concurrent join vs member_limit
	limit := 2
	_, err = db.Exec(`UPDATE community.communities SET member_limit = $1 WHERE id = $2`, limit, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	var okCount, fullCount atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			uid := uuid.Must(uuid.NewV7())
			_, err := repo.JoinCommunity(ctx, ports.JoinInput{
				CommunityID: created.ID, UserID: uid, MembershipID: uuid.Must(uuid.NewV7()),
				TargetStatus: "ACTIVE", AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
				Now: time.Now().UTC(),
			})
			switch {
			case err == nil:
				okCount.Add(1)
			case errors.Is(err, postgres.ErrCommunityFull):
				fullCount.Add(1)
			default:
				t.Errorf("unexpected join err: %v", err)
			}
		}()
	}
	wg.Wait()
	// owner already counts as 1; limit 2 → exactly one successful join among racers
	if okCount.Load() != 1 || fullCount.Load() != 7 {
		t.Fatalf("ok=%d full=%d (want 1/7)", okCount.Load(), fullCount.Load())
	}
}

func TestLifecycleArchiveRestoreDelete(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	owner := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()
	in := ports.CreateCommunityInput{
		ID: uuid.Must(uuid.NewV7()), OwnerUserID: owner,
		Slug: "life-cycle", SlugNormalized: "life-cycle", Name: "Life Cycle",
		Visibility: "PUBLIC", JoinPolicy: "OPEN",
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: now,
	}
	created, err := repo.CreateCommunity(ctx, in)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	archived, err := repo.TransitionLifecycle(ctx, ports.LifecycleInput{
		ID: created.ID, ExpectedVersion: created.Version, Action: ports.LifecycleArchive,
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(time.Second),
	})
	if err != nil || archived.State != "ARCHIVED" || archived.Version != created.Version+1 {
		t.Fatalf("archive=%+v err=%v", archived, err)
	}

	restored, err := repo.TransitionLifecycle(ctx, ports.LifecycleInput{
		ID: created.ID, ExpectedVersion: archived.Version, Action: ports.LifecycleRestore,
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(2 * time.Second),
	})
	if err != nil || restored.State != "ACTIVE" {
		t.Fatalf("restore=%+v err=%v", restored, err)
	}

	deleted, err := repo.TransitionLifecycle(ctx, ports.LifecycleInput{
		ID: created.ID, ExpectedVersion: restored.Version, Action: ports.LifecycleDelete,
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(3 * time.Second),
	})
	if err != nil || deleted.State != "DELETED" {
		t.Fatalf("delete=%+v err=%v", deleted, err)
	}

	if _, err := repo.GetHeaderByID(ctx, created.ID); !errors.Is(err, postgres.ErrNotFound) {
		t.Fatalf("get after delete want not found, got %v", err)
	}
	ok, err := repo.SlugAvailable(ctx, "life-cycle")
	if err != nil || !ok {
		t.Fatalf("slug should be free after delete: ok=%v err=%v", ok, err)
	}

	// Slug reusable for a new community.
	again, err := repo.CreateCommunity(ctx, ports.CreateCommunityInput{
		ID: uuid.Must(uuid.NewV7()), OwnerUserID: owner,
		Slug: "life-cycle", SlugNormalized: "life-cycle", Name: "Life Cycle 2",
		Visibility: "PUBLIC", JoinPolicy: "OPEN",
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: now.Add(4 * time.Second),
	})
	if err != nil {
		t.Fatalf("recreate slug: %v", err)
	}
	if again.Slug != "life-cycle" {
		t.Fatalf("unexpected slug %q", again.Slug)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	rows, err := db.Query(`
		SELECT event_type FROM community.outbox_events
		WHERE aggregate_id = $1
		ORDER BY created_at, event_id`, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var types []string
	for rows.Next() {
		var et string
		if err := rows.Scan(&et); err != nil {
			t.Fatal(err)
		}
		types = append(types, et)
	}
	want := []string{"community.created", "community.archived", "community.restored", "community.deleting"}
	// Create also writes channel outbox events; filter community lifecycle only.
	filtered := make([]string, 0, len(types))
	for _, et := range types {
		switch et {
		case "community.created", "community.archived", "community.restored", "community.deleting":
			filtered = append(filtered, et)
		}
	}
	if len(filtered) != len(want) {
		t.Fatalf("outbox types=%v want prefix %v", filtered, want)
	}
	for i := range want {
		if filtered[i] != want[i] {
			t.Fatalf("outbox[%d]=%s want %s (all=%v)", i, filtered[i], want[i], filtered)
		}
	}
}

func TestBanUnbanListHistory(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	owner := uuid.Must(uuid.NewV7())
	target := uuid.Must(uuid.NewV7())
	neverJoined := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()
	in := ports.CreateCommunityInput{
		ID: uuid.Must(uuid.NewV7()), OwnerUserID: owner,
		Slug: "ban-lab", SlugNormalized: "ban-lab", Name: "Ban Lab",
		Visibility: "PUBLIC", JoinPolicy: "OPEN",
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: now,
	}
	created, err := repo.CreateCommunity(ctx, in)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	joined, err := repo.JoinCommunity(ctx, ports.JoinInput{
		CommunityID: created.ID, UserID: target, MembershipID: uuid.Must(uuid.NewV7()),
		TargetStatus: "ACTIVE", AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(time.Second),
	})
	if err != nil || joined.MemberCount != 2 {
		t.Fatalf("join=%+v err=%v", joined, err)
	}

	reason := "abuse"
	ban, err := repo.BanMember(ctx, ports.BanMemberInput{
		CommunityID: created.ID, UserID: target, ActorUserID: owner,
		Reason: &reason, EndsAt: nil,
		BanRecordID: uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(2 * time.Second),
	})
	if err != nil || ban.Status != "ACTIVE" || ban.EndsAt != nil {
		t.Fatalf("perm ban=%+v err=%v", ban, err)
	}
	header, err := repo.GetHeaderByID(ctx, created.ID)
	if err != nil || header.MemberCount != 1 {
		t.Fatalf("count after ban=%d err=%v", header.MemberCount, err)
	}

	_, err = repo.BanMember(ctx, ports.BanMemberInput{
		CommunityID: created.ID, UserID: target, ActorUserID: owner,
		BanRecordID: uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(3 * time.Second),
	})
	if !errors.Is(err, postgres.ErrAlreadyBanned) {
		t.Fatalf("double ban want ErrAlreadyBanned, got %v", err)
	}

	_, err = repo.JoinCommunity(ctx, ports.JoinInput{
		CommunityID: created.ID, UserID: target, MembershipID: uuid.Must(uuid.NewV7()),
		TargetStatus: "ACTIVE", AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(4 * time.Second),
	})
	if !errors.Is(err, postgres.ErrBanned) {
		t.Fatalf("perm ban blocks join, got %v", err)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	erows, err := tx.Query(`
		EXPLAIN (FORMAT TEXT)
		SELECT id, user_id, actor_user_id, reason, starts_at, ends_at, revoked_at, status, version
		FROM community.member_ban_records
		WHERE community_id = $1 AND status = 'ACTIVE'
		ORDER BY user_id
		LIMIT 50`, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	var plan strings.Builder
	for erows.Next() {
		var line string
		if err := erows.Scan(&line); err != nil {
			erows.Close()
			t.Fatal(err)
		}
		plan.WriteString(line)
		plan.WriteByte('\n')
	}
	erows.Close()
	text := plan.String()
	if !strings.Contains(text, "uq_member_ban_records_active") {
		t.Fatalf("list active bans missing uq_member_ban_records_active:\n%s", text)
	}
	if strings.Contains(text, "Seq Scan") {
		t.Fatalf("seq scan on active bans:\n%s", text)
	}
	_ = tx.Rollback()

	active, err := repo.ListActiveBans(ctx, created.ID, nil, 50)
	if err != nil || len(active) != 1 || active[0].UserID != target {
		t.Fatalf("list active=%+v err=%v", active, err)
	}

	// never-joined ban
	neverBan, err := repo.BanMember(ctx, ports.BanMemberInput{
		CommunityID: created.ID, UserID: neverJoined, ActorUserID: owner,
		BanRecordID: uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(5 * time.Second),
	})
	if err != nil || neverBan.Status != "ACTIVE" {
		t.Fatalf("never-joined ban=%+v err=%v", neverBan, err)
	}
	active, err = repo.ListActiveBans(ctx, created.ID, nil, 50)
	if err != nil || len(active) != 2 {
		t.Fatalf("list after never-joined=%d err=%v", len(active), err)
	}

	hist, err := repo.ListBanHistory(ctx, created.ID, target, nil, 50)
	if err != nil || len(hist) != 1 || hist[0].Status != "ACTIVE" {
		t.Fatalf("history=%+v err=%v", hist, err)
	}

	if err := repo.UnbanMember(ctx, ports.UnbanMemberInput{
		CommunityID: created.ID, UserID: target, ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(6 * time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	var leftStatus string
	if err := db.QueryRow(`
		SELECT status FROM community.community_memberships
		WHERE community_id = $1 AND user_id = $2`, created.ID, target,
	).Scan(&leftStatus); err != nil || leftStatus != "LEFT" {
		t.Fatalf("after unban status=%s err=%v", leftStatus, err)
	}
	header, err = repo.GetHeaderByID(ctx, created.ID)
	if err != nil || header.MemberCount != 1 {
		t.Fatalf("unban must not bump count=%d err=%v", header.MemberCount, err)
	}

	rejoin, err := repo.JoinCommunity(ctx, ports.JoinInput{
		CommunityID: created.ID, UserID: target, MembershipID: uuid.Must(uuid.NewV7()),
		TargetStatus: "ACTIVE", AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(7 * time.Second),
	})
	if err != nil || rejoin.Status != "ACTIVE" || rejoin.MemberCount != 2 {
		t.Fatalf("rejoin after unban=%+v err=%v", rejoin, err)
	}

	hist, err = repo.ListBanHistory(ctx, created.ID, target, nil, 50)
	if err != nil || len(hist) != 1 || hist[0].Status != "REVOKED" {
		t.Fatalf("history after unban=%+v err=%v", hist, err)
	}

	var bannedOutbox, unbannedOutbox int
	if err := db.QueryRow(`SELECT count(*) FROM community.outbox_events WHERE event_type = 'member.banned'`).Scan(&bannedOutbox); err != nil || bannedOutbox < 2 {
		t.Fatalf("banned outbox=%d err=%v", bannedOutbox, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM community.outbox_events WHERE event_type = 'member.unbanned'`).Scan(&unbannedOutbox); err != nil || unbannedOutbox < 1 {
		t.Fatalf("unbanned outbox=%d err=%v", unbannedOutbox, err)
	}

	// temp ban with ends_at in the past → join succeeds
	tempUser := uuid.Must(uuid.NewV7())
	_, err = repo.JoinCommunity(ctx, ports.JoinInput{
		CommunityID: created.ID, UserID: tempUser, MembershipID: uuid.Must(uuid.NewV7()),
		TargetStatus: "ACTIVE", AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(8 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	past := now.Add(-time.Hour)
	_, err = repo.BanMember(ctx, ports.BanMemberInput{
		CommunityID: created.ID, UserID: tempUser, ActorUserID: owner,
		EndsAt:      &past,
		BanRecordID: uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(9 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	// Ban sets status BANNED with past banned_until; join path allows expired temp ban.
	tempRejoin, err := repo.JoinCommunity(ctx, ports.JoinInput{
		CommunityID: created.ID, UserID: tempUser, MembershipID: uuid.Must(uuid.NewV7()),
		TargetStatus: "ACTIVE", AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(10 * time.Second),
	})
	if err != nil || tempRejoin.Status != "ACTIVE" {
		t.Fatalf("expired temp ban rejoin=%+v err=%v", tempRejoin, err)
	}

	expiredHist, err := repo.ListBanHistory(ctx, created.ID, tempUser, nil, 50)
	if err != nil || len(expiredHist) < 1 {
		t.Fatalf("temp hist=%+v err=%v", expiredHist, err)
	}
	if expiredHist[0].Status != "EXPIRED" {
		t.Fatalf("want lazy EXPIRED, got %s", expiredHist[0].Status)
	}
}

func TestRolesCRUDGrantDelete(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	owner := uuid.Must(uuid.NewV7())
	member := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()
	in := ports.CreateCommunityInput{
		ID: uuid.Must(uuid.NewV7()), OwnerUserID: owner,
		Slug: "role-lab", SlugNormalized: "role-lab", Name: "Role Lab",
		Visibility: "PUBLIC", JoinPolicy: "OPEN",
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: now,
	}
	created, err := repo.CreateCommunity(ctx, in)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := repo.JoinCommunity(ctx, ports.JoinInput{
		CommunityID: created.ID, UserID: member, MembershipID: uuid.Must(uuid.NewV7()),
		TargetStatus: "ACTIVE", AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(time.Second),
	}); err != nil {
		t.Fatal(err)
	}

	header, err := repo.GetHeaderByID(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	basePV := header.PolicyVersion

	color := "#ff0000"
	r1, err := repo.CreateRole(ctx, ports.CreateRoleInput{
		CommunityID: created.ID, RoleID: uuid.Must(uuid.NewV7()),
		Name: "Moderator", Priority: 50,
		AllowBits: role.PermissionSet{}.With(role.BitKickMembers, role.BitViewChannel),
		ColorHex:  &color, ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(2 * time.Second),
	})
	if err != nil || r1.Name != "Moderator" {
		t.Fatalf("create r1=%+v err=%v", r1, err)
	}
	r2, err := repo.CreateRole(ctx, ports.CreateRoleInput{
		CommunityID: created.ID, RoleID: uuid.Must(uuid.NewV7()),
		Name: "Helper", Priority: 25,
		AllowBits:   role.PermissionSet{}.With(role.BitViewChannel),
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(3 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}

	roles, pv, err := repo.ListRoles(ctx, created.ID)
	if err != nil || len(roles) != 3 || pv != basePV+2 {
		t.Fatalf("list roles n=%d pv=%d base=%d err=%v", len(roles), pv, basePV, err)
	}
	if roles[0].Priority < roles[1].Priority {
		t.Fatalf("want priority DESC, got %d then %d", roles[0].Priority, roles[1].Priority)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	erows, err := tx.Query(`
		EXPLAIN (FORMAT TEXT)
		SELECT id, name, priority, allow_bits, deny_bits, is_default, is_managed, color_hex, version
		FROM community.community_roles
		WHERE community_id = $1
		ORDER BY priority DESC, id
		LIMIT 250`, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	var plan strings.Builder
	for erows.Next() {
		var line string
		if err := erows.Scan(&line); err != nil {
			erows.Close()
			t.Fatal(err)
		}
		plan.WriteString(line)
		plan.WriteByte('\n')
	}
	erows.Close()
	text := plan.String()
	if !strings.Contains(text, "idx_community_roles_community_priority") {
		t.Fatalf("list roles missing idx:\n%s", text)
	}
	if strings.Contains(text, "Seq Scan") {
		t.Fatalf("seq scan list roles:\n%s", text)
	}
	_ = tx.Rollback()

	createdGrant, err := repo.GrantRole(ctx, ports.GrantRoleInput{
		CommunityID: created.ID, UserID: member, RoleID: r1.ID,
		GrantID: uuid.Must(uuid.NewV7()), ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(4 * time.Second),
	})
	if err != nil || !createdGrant {
		t.Fatalf("grant created=%v err=%v", createdGrant, err)
	}
	again, err := repo.GrantRole(ctx, ports.GrantRoleInput{
		CommunityID: created.ID, UserID: member, RoleID: r1.ID,
		GrantID: uuid.Must(uuid.NewV7()), ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(5 * time.Second),
	})
	if err != nil || again {
		t.Fatalf("idempotent grant again=%v err=%v", again, err)
	}

	tx2, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx2.Rollback() }()
	if _, err := tx2.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	erows2, err := tx2.Query(`
		EXPLAIN (FORMAT TEXT)
		SELECT g.membership_id, m.user_id, g.granted_at, g.expires_at
		FROM community.membership_role_grants g
		JOIN community.community_memberships m ON m.id = g.membership_id
		WHERE g.role_id = $1 AND g.community_id = $2
		  AND (g.expires_at IS NULL OR g.expires_at > now())
		ORDER BY g.membership_id
		LIMIT 50`, r1.ID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	plan.Reset()
	for erows2.Next() {
		var line string
		if err := erows2.Scan(&line); err != nil {
			erows2.Close()
			t.Fatal(err)
		}
		plan.WriteString(line)
		plan.WriteByte('\n')
	}
	erows2.Close()
	text = plan.String()
	if !strings.Contains(text, "idx_membership_role_grants_role_membership") {
		t.Fatalf("role members missing idx:\n%s", text)
	}
	_ = tx2.Rollback()

	holders, err := repo.ListRoleMembers(ctx, created.ID, r1.ID, nil, 50)
	if err != nil || len(holders) != 1 || holders[0].UserID != member {
		t.Fatalf("holders=%+v err=%v", holders, err)
	}

	if err := repo.RevokeRole(ctx, ports.RevokeRoleInput{
		CommunityID: created.ID, UserID: member, RoleID: r1.ID, ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(6 * time.Second),
	}); err != nil {
		t.Fatal(err)
	}

	// seed ROLE override then delete role → override gone
	chID := in.GeneralID
	_, err = db.Exec(`
		INSERT INTO community.channel_permission_overrides (
			id, channel_id, community_id, principal_type, principal_id,
			allow_bits, deny_bits
		) VALUES ($1,$2,$3,'ROLE',$4,$5::bit(128),$6::bit(128))`,
		uuid.Must(uuid.NewV7()), chID, created.ID, r1.ID,
		role.PermissionSet{}.With(role.BitViewChannel).BitString(),
		role.PermissionSet{}.BitString(),
	)
	if err != nil {
		t.Fatalf("seed override: %v", err)
	}
	if _, err := repo.GrantRole(ctx, ports.GrantRoleInput{
		CommunityID: created.ID, UserID: member, RoleID: r1.ID,
		GrantID: uuid.Must(uuid.NewV7()), ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(7 * time.Second),
	}); err != nil {
		t.Fatal(err)
	}

	if err := repo.DeleteRole(ctx, ports.DeleteRoleInput{
		CommunityID: created.ID, RoleID: r1.ID, ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(8 * time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	var ovCount, grantCount int
	if err := db.QueryRow(`
		SELECT count(*) FROM community.channel_permission_overrides
		WHERE principal_type='ROLE' AND principal_id=$1`, r1.ID).Scan(&ovCount); err != nil || ovCount != 0 {
		t.Fatalf("overrides left=%d err=%v", ovCount, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM community.membership_role_grants WHERE role_id=$1`, r1.ID).Scan(&grantCount); err != nil || grantCount != 0 {
		t.Fatalf("grants left=%d err=%v", grantCount, err)
	}
	header, err = repo.GetHeaderByID(ctx, created.ID)
	if err != nil || header.PolicyVersion < basePV+3 {
		t.Fatalf("policy_version=%d want >= %d err=%v", header.PolicyVersion, basePV+3, err)
	}
	var deletedOutbox int
	if err := db.QueryRow(`SELECT count(*) FROM community.outbox_events WHERE event_type='role.deleted'`).Scan(&deletedOutbox); err != nil || deletedOutbox < 1 {
		t.Fatalf("role.deleted outbox=%d err=%v", deletedOutbox, err)
	}

	snap, err := repo.LoadAuthzSnapshot(ctx, created.ID, member, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, er := range snap.Roles {
		if er.ID == r1.ID {
			t.Fatal("deleted role still in authz snapshot")
		}
	}

	// concurrent reorder → one VERSION_CONFLICT
	r2loaded, err := repo.GetRole(ctx, created.ID, r2.ID)
	if err != nil {
		t.Fatal(err)
	}
	var okCount, conflictCount atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(pri int) {
			defer wg.Done()
			err := repo.ReorderRoles(ctx, ports.ReorderRolesInput{
				CommunityID: created.ID,
				Items: []ports.RoleOrderItem{{
					RoleID: r2.ID, Priority: pri, ExpectedVersion: r2loaded.Version,
				}},
				ActorUserID: owner, ActorIsOwner: true, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
				Now: time.Now().UTC(),
			})
			switch {
			case err == nil:
				okCount.Add(1)
			case errors.Is(err, postgres.ErrVersionConflict):
				conflictCount.Add(1)
			default:
				t.Errorf("unexpected reorder err: %v", err)
			}
		}(30 + i)
	}
	wg.Wait()
	if okCount.Load() != 1 || conflictCount.Load() != 1 {
		t.Fatalf("reorder ok=%d conflict=%d want 1/1", okCount.Load(), conflictCount.Load())
	}

	_, err = repo.CreateRole(ctx, ports.CreateRoleInput{
		CommunityID: created.ID, RoleID: uuid.Must(uuid.NewV7()),
		Name: "Helper", Priority: 10, ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(9 * time.Second),
	})
	if !errors.Is(err, postgres.ErrRoleNameTaken) {
		t.Fatalf("duplicate name want ErrRoleNameTaken, got %v", err)
	}
}

func TestChannelsC2LifecycleOverrides(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	owner := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()
	in := ports.CreateCommunityInput{
		ID: uuid.Must(uuid.NewV7()), OwnerUserID: owner,
		Slug: "c2-lab", SlugNormalized: "c2-lab", Name: "C2 Lab",
		Visibility: "PUBLIC", JoinPolicy: "OPEN",
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: now,
	}
	if _, err := repo.CreateCommunity(ctx, in); err != nil {
		t.Fatal(err)
	}

	ch, err := repo.CreateChannel(ctx, ports.CreateChannelInput{
		CommunityID: in.ID, ChannelID: uuid.Must(uuid.NewV7()), CategoryID: &in.CategoryID,
		Name: "temp", Slug: "temp", ChannelType: "TEXT", Visibility: "INHERIT",
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}

	archived, detail, err := repo.ArchiveChannel(ctx, ports.ChannelLifecycleInput{
		ChannelID: ch.ID, ExpectedVersion: ch.Version, ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()), Now: now.Add(2 * time.Second),
	})
	if err != nil || archived || detail.State != "ARCHIVED" {
		t.Fatalf("archive already=%v detail=%+v err=%v", archived, detail, err)
	}
	bits, ok := role.EvaluateEffective(role.EffectiveInput{
		OwnerUserID: owner, UserID: owner, MembershipID: in.MembershipID, MemberStatus: "ACTIVE",
		CommunityID: in.ID, CommunityState: "ACTIVE",
		Roles: []role.EvalRole{{ID: in.RoleID, Allow: role.EveryoneDefaultAllow, IsDefault: true}},
		Channel: &role.ChannelEval{
			ID: ch.ID, CommunityID: in.ID, Visibility: "INHERIT", State: "ARCHIVED", ChannelType: "TEXT",
		},
		Now: now,
	})
	if !ok || bits.Has(role.BitSendMessages) || !bits.Has(role.BitViewChannel) {
		t.Fatalf("archived eval ok=%v send=%v view=%v", ok, bits.Has(role.BitSendMessages), bits.Has(role.BitViewChannel))
	}

	restored, err := repo.RestoreChannel(ctx, ports.ChannelLifecycleInput{
		ChannelID: ch.ID, ExpectedVersion: detail.Version, ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()), Now: now.Add(3 * time.Second),
	})
	if err != nil || restored.State != "ACTIVE" {
		t.Fatalf("restore=%+v err=%v", restored, err)
	}

	ov, err := repo.UpsertChannelOverride(ctx, ports.UpsertChannelOverrideInput{
		ChannelID: ch.ID, OverrideID: uuid.Must(uuid.NewV7()),
		PrincipalType: "ROLE", PrincipalID: in.RoleID,
		AllowBits: role.PermissionSet{}.With(role.BitViewChannel), DenyBits: role.PermissionSet{},
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(4 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	listed, err := repo.ListChannelOverrides(ctx, ch.ID)
	if err != nil || len(listed) != 1 || listed[0].ID != ov.ID {
		t.Fatalf("list=%+v err=%v", listed, err)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(`
		EXPLAIN (FORMAT TEXT)
		SELECT id, channel_id, community_id, principal_type, principal_id, allow_bits, deny_bits, priority, version, updated_at
		FROM community.channel_permission_overrides
		WHERE channel_id = $1
		ORDER BY principal_type, principal_id`, ch.ID)
	if err != nil {
		t.Fatal(err)
	}
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		plan.WriteString(line)
		plan.WriteByte('\n')
	}
	rows.Close()
	text := plan.String()
	if !strings.Contains(text, "uq_channel_permission_overrides_channel_principal") {
		t.Fatalf("plan missing uq index:\n%s", text)
	}
	if strings.Contains(text, "Seq Scan") {
		t.Fatalf("unexpected Seq Scan:\n%s", text)
	}
	_ = tx.Rollback()

	afterPut, err := repo.GetChannelDetail(ctx, ch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterPut.PermissionVersion < 2 {
		t.Fatalf("permission_version=%d", afterPut.PermissionVersion)
	}
	if err := repo.DeleteChannelOverride(ctx, ports.DeleteChannelOverrideInput{
		ChannelID: ch.ID, PrincipalType: "ROLE", PrincipalID: in.RoleID,
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(5 * time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	var permEvents int
	if err := db.QueryRow(`
		SELECT COUNT(*) FROM community.outbox_events
		WHERE aggregate_id = $1 AND event_type = 'channel.permissions_changed'`, ch.ID).Scan(&permEvents); err != nil {
		t.Fatal(err)
	}
	if permEvents < 2 {
		t.Fatalf("permissions_changed events=%d", permEvents)
	}

	delVer := afterPut.Version + 1 // bumped by delete override
	metaCID, _, ver, err := repo.LookupChannelMeta(ctx, ch.ID)
	if err != nil || metaCID != in.ID {
		t.Fatalf("meta err=%v", err)
	}
	already, err := repo.SoftDeleteChannel(ctx, ports.ChannelLifecycleInput{
		ChannelID: ch.ID, ExpectedVersion: ver, ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()), Now: now.Add(6 * time.Second),
	})
	if err != nil || already {
		t.Fatalf("soft delete already=%v err=%v", already, err)
	}
	_ = delVer
	already, err = repo.SoftDeleteChannel(ctx, ports.ChannelLifecycleInput{
		ChannelID: ch.ID, ExpectedVersion: 1, ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()), Now: now.Add(7 * time.Second),
	})
	if err != nil || !already {
		t.Fatalf("idempotent delete already=%v err=%v", already, err)
	}

	_, err = repo.CreateChannel(ctx, ports.CreateChannelInput{
		CommunityID: in.ID, ChannelID: uuid.Must(uuid.NewV7()), CategoryID: &in.CategoryID,
		Name: "temp2", Slug: "temp", ChannelType: "TEXT", Visibility: "INHERIT",
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(8 * time.Second),
	})
	if err != nil {
		t.Fatalf("IX-3 slug reuse after delete: %v", err)
	}
}

func TestChannelsC1TreeMoveVisibility(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	owner := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()
	in := ports.CreateCommunityInput{
		ID: uuid.Must(uuid.NewV7()), OwnerUserID: owner,
		Slug: "chan-lab", SlugNormalized: "chan-lab", Name: "Chan Lab",
		Visibility: "PUBLIC", JoinPolicy: "OPEN",
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: now,
	}
	if _, err := repo.CreateCommunity(ctx, in); err != nil {
		t.Fatal(err)
	}

	cat, err := repo.CreateCategory(ctx, ports.CreateCategoryInput{
		CommunityID: in.ID, CategoryID: uuid.Must(uuid.NewV7()), Name: "Extra",
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(time.Second),
	})
	if err != nil || cat.Position != 2048 {
		t.Fatalf("create category=%+v err=%v", cat, err)
	}

	ch1, err := repo.CreateChannel(ctx, ports.CreateChannelInput{
		CommunityID: in.ID, ChannelID: uuid.Must(uuid.NewV7()), CategoryID: &cat.ID,
		Name: "alpha", Slug: "alpha", ChannelType: "TEXT", Visibility: "INHERIT",
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(2 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	ch2, err := repo.CreateChannel(ctx, ports.CreateChannelInput{
		CommunityID: in.ID, ChannelID: uuid.Must(uuid.NewV7()), CategoryID: &cat.ID,
		Name: "beta", Slug: "beta", ChannelType: "TEXT", Visibility: "INHERIT",
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(3 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}

	tree, err := repo.LoadChannelTree(ctx, in.ID, owner)
	if err != nil || !tree.Found || len(tree.Categories) < 2 || len(tree.Channels) < 4 {
		t.Fatalf("tree cats=%d chs=%d err=%v", len(tree.Categories), len(tree.Channels), err)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sql, index string
	}{
		{
			`EXPLAIN (FORMAT TEXT) SELECT id, name, position, version FROM community.channel_categories WHERE community_id = $1 AND state = 'ACTIVE' ORDER BY position, id`,
			"idx_channel_categories_community_position",
		},
		{
			`EXPLAIN (FORMAT TEXT) SELECT id, category_id, name, slug, channel_type, visibility, topic, position, nsfw, state, permission_version, version FROM community.channels WHERE community_id = $1 AND state <> 'DELETED' ORDER BY category_id, position, id`,
			"idx_channels_community_category_position",
		},
	} {
		rows, err := tx.Query(tc.sql, in.ID)
		if err != nil {
			t.Fatal(err)
		}
		var plan strings.Builder
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			plan.WriteString(line)
			plan.WriteByte('\n')
		}
		rows.Close()
		text := plan.String()
		if !strings.Contains(text, tc.index) {
			t.Fatalf("plan missing %q:\n%s", tc.index, text)
		}
		if strings.Contains(text, "Seq Scan") {
			t.Fatalf("unexpected Seq Scan:\n%s", text)
		}
	}
	_ = tx.Rollback()

	// move ch2 before ch1
	moved, err := repo.MoveChannel(ctx, ports.MoveChannelInput{
		ChannelID: ch2.ID, ExpectedVersion: ch2.Version, SetCategory: true, CategoryID: &cat.ID,
		AfterID: &ch1.ID, ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(4 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	if moved.Position >= ch1.Position {
		// after_id means insert before ch1, so position should be < ch1
		t.Fatalf("moved position=%v ch1=%v", moved.Position, ch1.Position)
	}

	var okCount, conflictCount atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := repo.MoveChannel(ctx, ports.MoveChannelInput{
				ChannelID: ch1.ID, ExpectedVersion: ch1.Version, ClearCategory: true,
				ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
				Now: time.Now().UTC(),
			})
			switch {
			case err == nil:
				okCount.Add(1)
			case errors.Is(err, postgres.ErrVersionConflict):
				conflictCount.Add(1)
			default:
				t.Errorf("unexpected move err: %v", err)
			}
		}()
	}
	wg.Wait()
	if okCount.Load() != 1 || conflictCount.Load() != 1 {
		t.Fatalf("concurrent move ok=%d conflict=%d", okCount.Load(), conflictCount.Load())
	}

	detail, err := repo.GetChannelDetail(ctx, ch2.ID)
	if err != nil {
		t.Fatal(err)
	}
	vis := "PRIVATE"
	patched, err := repo.PatchChannel(ctx, ports.PatchChannelInput{
		ChannelID: ch2.ID, ExpectedVersion: detail.Version, Visibility: &vis,
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()),
		OutboxID: uuid.Must(uuid.NewV7()), OutboxPermID: uuid.Must(uuid.NewV7()),
		Now: now.Add(5 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	if patched.PermissionVersion != detail.PermissionVersion+1 {
		t.Fatalf("permission_version=%d want %d", patched.PermissionVersion, detail.PermissionVersion+1)
	}

	var outboxTypes []string
	rows, err := db.Query(`SELECT event_type FROM community.outbox_events WHERE aggregate_id = $1 ORDER BY created_at`, ch2.ID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var et string
		if err := rows.Scan(&et); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		outboxTypes = append(outboxTypes, et)
	}
	rows.Close()
	hasPerm := false
	for _, et := range outboxTypes {
		if et == "channel.permissions_changed" {
			hasPerm = true
		}
	}
	if !hasPerm {
		t.Fatalf("missing permissions_changed in %v", outboxTypes)
	}

	_, err = repo.ArchiveCategory(ctx, ports.ArchiveCategoryInput{
		CommunityID: in.ID, CategoryID: cat.ID, ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(6 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	ch2after, err := repo.GetChannelDetail(ctx, ch2.ID)
	if err != nil || ch2after.CategoryID != nil {
		t.Fatalf("after archive category_id=%v err=%v", ch2after.CategoryID, err)
	}
	already, err := repo.ArchiveCategory(ctx, ports.ArchiveCategoryInput{
		CommunityID: in.ID, CategoryID: cat.ID, ActorUserID: owner,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(7 * time.Second),
	})
	if err != nil || !already {
		t.Fatalf("idempotent archive already=%v err=%v", already, err)
	}

	_, err = repo.CreateChannel(ctx, ports.CreateChannelInput{
		CommunityID: in.ID, ChannelID: uuid.Must(uuid.NewV7()),
		Name: "alpha2", Slug: "alpha", ChannelType: "TEXT", Visibility: "INHERIT",
		ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: now.Add(8 * time.Second),
	})
	if !errors.Is(err, postgres.ErrSlugTaken) {
		t.Fatalf("live slug conflict want ErrSlugTaken, got %v", err)
	}
}

func seedCommunities(t *testing.T, db *sql.DB, owner uuid.UUID, n int) {
	t.Helper()
	allow := role.EveryoneDefaultAllow.BitString()
	deny := role.PermissionSet{}.BitString()
	for i := 0; i < n; i++ {
		id := uuid.Must(uuid.NewV7())
		slug := fmt.Sprintf("seed-%04d", i)
		_, err := db.Exec(`
			INSERT INTO community.communities (
				id, owner_user_id, slug, slug_normalized, name, visibility, join_policy, state, member_count
			) VALUES ($1,$2,$3,$3,$4,'PUBLIC','OPEN','ACTIVE',1)`,
			id, owner, slug, "Seed "+slug)
		if err != nil {
			t.Fatalf("seed community %d: %v", i, err)
		}
		roleID := uuid.Must(uuid.NewV7())
		_, err = db.Exec(`
			INSERT INTO community.community_roles (
				id, community_id, name, priority, allow_bits, deny_bits, is_default, is_managed
			) VALUES ($1,$2,'@everyone',0,$3::bit(128),$4::bit(128),true,true)`,
			roleID, id, allow, deny)
		if err != nil {
			t.Fatalf("seed role %d: %v", i, err)
		}
		memID := uuid.Must(uuid.NewV7())
		_, err = db.Exec(`
			INSERT INTO community.community_memberships (
				id, community_id, user_id, status, joined_at
			) VALUES ($1,$2,$3,'ACTIVE',now())`, memID, id, owner)
		if err != nil {
			t.Fatalf("seed membership %d: %v", i, err)
		}
	}
}
