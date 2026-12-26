package integration_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/google/uuid"
)

// TestMembersAuthzMatchesSingleUserOracle: #64 (many users, one channel) must
// decide exactly like the single-user evaluation for every user, channel and
// permission; #65 is the community-level variant; #63 lists role members.
func TestMembersAuthzMatchesSingleUserOracle(t *testing.T) {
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

	owner, member, granted, denied, banned, stranger :=
		uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()),
		uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	a := seedAuthzCommunity(t, repo, owner, "members-authz-a")
	b := seedAuthzCommunity(t, repo, owner, "members-authz-b")
	joinActive(t, repo, a.communityID, member)
	grantedMembership := joinActive(t, repo, a.communityID, granted)
	deniedMembership := joinActive(t, repo, a.communityID, denied)
	joinActive(t, repo, a.communityID, banned)
	if _, err := db.Exec(`UPDATE community.community_memberships SET status='BANNED' WHERE community_id=$1 AND user_id=$2`, a.communityID, banned); err != nil {
		t.Fatal(err)
	}

	// A role that may see the (otherwise hidden) announcements channel and manage the community.
	view := role.PermissionSet{}.With(role.BitViewChannel)
	send := role.PermissionSet{}.With(role.BitSendMessages)
	modRole := uuid.Must(uuid.NewV7())
	modBits := role.PermissionSet{}.With(role.BitViewChannel).With(role.BitManageCommunity)
	if _, err := db.Exec(`INSERT INTO community.community_roles (id, community_id, name, priority, allow_bits, deny_bits)
		VALUES ($1, $2, 'mods', 10, $3::bit(128), $4::bit(128))`, modRole, a.communityID, modBits.BitString(), role.PermissionSet{}.BitString()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO community.membership_role_grants (id, community_id, membership_id, role_id)
		VALUES ($1, $2, $3, $4)`, uuid.Must(uuid.NewV7()), a.communityID, grantedMembership, modRole); err != nil {
		t.Fatal(err)
	}
	insertOverride(t, db, a.communityID, a.announceID, "ROLE", a.everyoneRoleID, role.PermissionSet{}, view)
	insertOverride(t, db, a.communityID, a.announceID, "ROLE", modRole, view, role.PermissionSet{})
	insertOverride(t, db, a.communityID, a.generalID, "MEMBER", deniedMembership, role.PermissionSet{}, send)

	users := []uuid.UUID{owner, member, granted, denied, banned, stranger}
	h := &internalauthz.UsersHandler{Repo: repo}

	t.Run("check_users_equals_oracle", func(t *testing.T) {
		for _, ch := range []uuid.UUID{a.generalID, a.announceID} {
			for _, need := range [][]string{{"VIEW_CHANNEL"}, {"SEND_MESSAGES"}, {"VIEW_CHANNEL", "READ_HISTORY"}} {
				out, err := h.Handle(ctx, internalauthz.UsersInput{ChannelID: ch, UserIDs: users, Need: need})
				if err != nil {
					t.Fatal(err)
				}
				if out.CommunityID != a.communityID || len(out.Items) != len(users) {
					t.Fatalf("shape: %+v", out)
				}
				for i, it := range out.Items {
					want, _ := referenceDecision(t, repo, users[i], ch, need)
					if it.UserID != users[i] || it.Allowed != want {
						t.Fatalf("user #%d ch=%s need=%v: got %v want %v", i, ch, need, it.Allowed, want)
					}
				}
			}
		}
	})

	t.Run("expected_decisions", func(t *testing.T) {
		out, err := h.Handle(ctx, internalauthz.UsersInput{ChannelID: a.announceID, UserIDs: users, Need: []string{"VIEW_CHANNEL"}})
		if err != nil {
			t.Fatal(err)
		}
		// owner sees all; plain member hidden by @everyone deny; role grant re-allows;
		// banned and stranger never.
		for i, want := range []bool{true, false, true, false, false, false} {
			if out.Items[i].Allowed != want {
				t.Fatalf("announce VIEW user #%d = %v, want %v", i, out.Items[i].Allowed, want)
			}
		}
		out, err = h.Handle(ctx, internalauthz.UsersInput{ChannelID: a.generalID, UserIDs: []uuid.UUID{denied, member, member}, Need: []string{"SEND_MESSAGES"}})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Items) != 2 || out.Items[0].Allowed || !out.Items[1].Allowed {
			t.Fatalf("member override + de-dup: %+v", out.Items)
		}
	})

	t.Run("validation", func(t *testing.T) {
		if _, err := h.Handle(ctx, internalauthz.UsersInput{ChannelID: uuid.Must(uuid.NewV7()), UserIDs: users, Need: []string{"VIEW_CHANNEL"}}); err == nil {
			t.Fatal("unknown channel must be not found")
		}
		too := make([]uuid.UUID, internalauthz.MaxUsers+1)
		for i := range too {
			too[i] = uuid.Must(uuid.NewV7())
		}
		if _, err := h.Handle(ctx, internalauthz.UsersInput{ChannelID: a.generalID, UserIDs: too, Need: []string{"VIEW_CHANNEL"}}); err == nil {
			t.Fatal("over cap must be refused")
		}
		if _, err := h.Handle(ctx, internalauthz.UsersInput{ChannelID: a.generalID, UserIDs: users}); err == nil {
			t.Fatal("empty need must be refused")
		}
	})

	t.Run("community_check", func(t *testing.T) {
		ch := &internalauthz.CommunityHandler{Repo: repo}
		for i, want := range []bool{true, false, true, false, false, false} {
			out, err := ch.Handle(ctx, internalauthz.CommunityInput{UserID: users[i], CommunityID: a.communityID, Need: []string{"MANAGE_COMMUNITY"}})
			if err != nil {
				t.Fatal(err)
			}
			if out.Allowed != want {
				t.Fatalf("MANAGE_COMMUNITY user #%d = %v, want %v", i, out.Allowed, want)
			}
		}
		out, _ := ch.Handle(ctx, internalauthz.CommunityInput{UserID: owner, CommunityID: a.communityID, Need: []string{"MANAGE_COMMUNITY"}})
		if !out.IsOwner || out.MemberStatus != "ACTIVE" {
			t.Fatalf("owner: %+v", out)
		}
		// Membership in A grants nothing in B; unknown community is a denial, not an error.
		if out, err := ch.Handle(ctx, internalauthz.CommunityInput{UserID: granted, CommunityID: b.communityID, Need: []string{"VIEW_CHANNEL"}}); err != nil || out.Allowed {
			t.Fatalf("cross-community: %+v %v", out, err)
		}
		if out, err := ch.Handle(ctx, internalauthz.CommunityInput{UserID: owner, CommunityID: uuid.Must(uuid.NewV7()), Need: []string{"VIEW_CHANNEL"}}); err != nil || out.Allowed || out.IsOwner {
			t.Fatalf("unknown community: %+v %v", out, err)
		}
		// Hierarchy for moderation outside Community (Media voice): owner
		// outranks everyone, the mods role (priority 10) outranks a plain
		// member, nobody outranks the owner, equals do not outrank each other,
		// and a non-member actor outranks nobody.
		for _, tc := range []struct {
			name          string
			actor, target uuid.UUID
			want          bool
		}{
			{"owner>mod", owner, granted, true},
			{"mod>member", granted, member, true},
			{"member>mod", member, granted, false},
			{"mod>owner", granted, owner, false},
			{"member>member", member, denied, false},
			{"stranger>member", stranger, member, false},
			{"self", member, member, true},
		} {
			out, err := ch.Handle(ctx, internalauthz.CommunityInput{UserID: tc.actor, CommunityID: a.communityID, Need: []string{"VIEW_CHANNEL"}, TargetUserID: tc.target})
			if err != nil || out.CanModerate != tc.want {
				t.Fatalf("%s: can_moderate=%v err=%v, want %v", tc.name, out.CanModerate, err, tc.want)
			}
		}
	})

	t.Run("role_members", func(t *testing.T) {
		rm := &internalauthz.RoleMembersHandler{Repo: repo}
		out, err := rm.Handle(ctx, internalauthz.RoleMembersInput{CommunityID: a.communityID, RoleID: modRole})
		if err != nil || len(out.UserIDs) != 1 || out.UserIDs[0] != granted || out.Truncated {
			t.Fatalf("role members: %+v %v", out, err)
		}
		// The same role id under another community returns nothing (tenant scoping).
		out, err = rm.Handle(ctx, internalauthz.RoleMembersInput{CommunityID: b.communityID, RoleID: modRole})
		if err != nil || len(out.UserIDs) != 0 {
			t.Fatalf("cross-community role: %+v %v", out, err)
		}
		// Truncation without COUNT: limit 0 members visible → cap+1 probe.
		extra := uuid.Must(uuid.NewV7())
		extraMembership := joinActive(t, repo, a.communityID, extra)
		if _, err := db.Exec(`INSERT INTO community.membership_role_grants (id, community_id, membership_id, role_id)
			VALUES ($1, $2, $3, $4)`, uuid.Must(uuid.NewV7()), a.communityID, extraMembership, modRole); err != nil {
			t.Fatal(err)
		}
		out, err = rm.Handle(ctx, internalauthz.RoleMembersInput{CommunityID: a.communityID, RoleID: modRole, Limit: 1})
		if err != nil || len(out.UserIDs) != 1 || !out.Truncated {
			t.Fatalf("truncation: %+v %v", out, err)
		}
	})

	t.Run("explain", func(t *testing.T) {
		// Realistic cardinality: 5k more members (schema-agnostic clone of one row),
		// so the planner prices user_id = ANY like a real community.
		if _, err := db.Exec(`
			INSERT INTO community.community_memberships
			SELECT (jsonb_populate_record(NULL::community.community_memberships, to_jsonb(m) || jsonb_build_object(
			        'id', gen_random_uuid(), 'user_id', gen_random_uuid()))).*
			FROM community.community_memberships m, generate_series(1, 5000) g
			WHERE m.community_id = $1 AND m.user_id = $2`, a.communityID, member); err != nil {
			t.Fatal(err)
		}
		for _, tbl := range []string{"communities", "community_memberships", "community_roles", "membership_role_grants", "channels", "channel_permission_overrides"} {
			if _, err := db.Exec(`ANALYZE community.` + tbl); err != nil {
				t.Fatal(err)
			}
		}
		ids := "{" + strings.Join([]string{owner.String(), member.String(), granted.String()}, ",") + "}"
		for name, c := range map[string]struct {
			sql  string
			args []any
			want string
		}{
			"memberships": {`SELECT user_id FROM community.community_memberships WHERE community_id = $1 AND user_id = ANY($2)`,
				[]any{a.communityID, ids}, "uq_community_memberships_community_user"},
			"overrides": {`SELECT o.principal_id FROM community.channels c
				LEFT JOIN community.channel_permission_overrides o ON o.channel_id = c.id WHERE c.id = $1`,
				[]any{a.generalID}, "uq_channel_permission_overrides_channel_principal"},
			"role_members": {`SELECT m.user_id FROM community.membership_role_grants g
				JOIN community.community_memberships m ON m.id = g.membership_id
				WHERE g.role_id = $2 AND g.community_id = $1 AND m.status = 'ACTIVE'
				ORDER BY g.membership_id LIMIT 501`, []any{a.communityID, modRole}, "idx_membership_role_grants_role_membership"},
		} {
			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
				t.Fatal(err)
			}
			rows, err := tx.Query(`EXPLAIN (COSTS OFF) `+c.sql, c.args...)
			if err != nil {
				t.Fatal(err)
			}
			var plan strings.Builder
			for rows.Next() {
				var line string
				_ = rows.Scan(&line)
				plan.WriteString(line + "\n")
			}
			rows.Close()
			_ = tx.Rollback()
			if !strings.Contains(plan.String(), c.want) {
				t.Fatalf("%s: expected %s\n%s", name, c.want, plan.String())
			}
		}
	})
	_ = time.Now
}
