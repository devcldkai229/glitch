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
