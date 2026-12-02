package integration_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// TestGlintSchemaInvariants checks the CHECKs and uniques Publishing relies
// on (GL-ADR-038): origin scope and audience per origin, one active
// placement per surface, the placement cap, comment depth and same-Glint
// replies, one poll vote per user.
func TestGlintSchemaInvariants(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	author, community, channel := id(), id(), id()
	insert := func(origin string, comm, ch *uuid.UUID, audience string) (uuid.UUID, error) {
		g := id()
		_, err := pool.Exec(ctx, `INSERT INTO publishing.glints (id, author_user_id, origin_type, community_id, channel_id,
			format, audience, state, published_at) VALUES ($1, $2, $3, $4, $5, 'TEXT', $6, 'PUBLISHED', now())`,
			g, author, origin, comm, ch, audience)
		return g, err
	}
	expectErr := func(err error, frag string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), frag) {
			t.Fatalf("want error containing %q, got %v", frag, err)
		}
	}

	personal, err := insert("PERSONAL", nil, nil, "FOLLOWERS")
	if err != nil {
		t.Fatal(err)
	}
	chGlint, err := insert("CHANNEL", &community, &channel, "CHANNEL")
	if err != nil {
		t.Fatal(err)
	}
	// Scope must match origin; audience must belong to origin.
	_, err = insert("PERSONAL", &community, nil, "PUBLIC")
	expectErr(err, "chk_glints_scope")
	_, err = insert("CHANNEL", &community, nil, "CHANNEL")
	expectErr(err, "chk_glints_scope")
	_, err = insert("CHANNEL", &community, &channel, "PUBLIC") // a channel Glint can never be wider than the channel
	expectErr(err, "chk_glints_audience")
	_, err = insert("COMMUNITY", &community, nil, "FOLLOWERS")
	expectErr(err, "chk_glints_audience")
	// PUBLISHED needs published_at.
	_, err = pool.Exec(ctx, `INSERT INTO publishing.glints (id, author_user_id, origin_type, format, audience, state)
		VALUES ($1, $2, 'PERSONAL', 'TEXT', 'PUBLIC', 'PUBLISHED')`, id(), author)
	expectErr(err, "chk_glints_published_at")

	// One active placement per (surface, glint); a removed one can be re-added.
	place := func(g uuid.UUID, state string) error {
		_, err := pool.Exec(ctx, `INSERT INTO publishing.glint_placements (id, glint_id, surface_type, surface_id, placed_by, state, placed_at)
			VALUES ($1, $2, 'COMMUNITY_FEATURED', $3, $4, $5, now())`, id(), g, community, author, state)
		return err
	}
	if err := place(chGlint, "ACTIVE"); err != nil {
		t.Fatal(err)
	}
	expectErr(place(chGlint, "ACTIVE"), "uq_glint_placements_active")
	if err := place(chGlint, "REMOVED"); err != nil {
		t.Fatalf("removed history row: %v", err)
	}
	// The per-surface counter caps placements at 10.
	if _, err := pool.Exec(ctx, `INSERT INTO publishing.placement_surfaces (surface_type, surface_id, active_count)
		VALUES ('COMMUNITY_FEATURED', $1, 10)`, community); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `UPDATE publishing.placement_surfaces SET active_count = active_count + 1 WHERE surface_id = $1`, community)
	expectErr(err, "chk_placement_surfaces_count")

	// Comments: depth 0/1 only; a reply stays on its parent's Glint.
	top := id()
	if _, err := pool.Exec(ctx, `INSERT INTO publishing.glint_comments (id, glint_id, author_user_id, body) VALUES ($1, $2, $3, 'hi')`,
		top, personal, author); err != nil {
		t.Fatal(err)
	}
	reply := id()
	if _, err := pool.Exec(ctx, `INSERT INTO publishing.glint_comments (id, glint_id, author_user_id, parent_id, depth, body)
		VALUES ($1, $2, $3, $4, 1, 'reply')`, reply, personal, author, top); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO publishing.glint_comments (id, glint_id, author_user_id, parent_id, depth, body)
		VALUES ($1, $2, $3, $4, 1, 'cross')`, id(), chGlint, author, top)
	expectErr(err, "fk_glint_comments_parent")
	_, err = pool.Exec(ctx, `INSERT INTO publishing.glint_comments (id, glint_id, author_user_id, parent_id, depth, body)
		VALUES ($1, $2, $3, $4, 2, 'deep')`, id(), personal, author, reply)
	expectErr(err, "chk_glint_comments_depth")

	// Poll: one vote per user, only on an existing option.
	if _, err := pool.Exec(ctx, `INSERT INTO publishing.glint_poll_options (glint_id, position, label) VALUES ($1, 0, 'A'), ($1, 1, 'B')`, personal); err != nil {
		t.Fatal(err)
	}
	voter := id()
	if _, err := pool.Exec(ctx, `INSERT INTO publishing.glint_poll_votes (glint_id, user_id, position) VALUES ($1, $2, 0)`, personal, voter); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO publishing.glint_poll_votes (glint_id, user_id, position) VALUES ($1, $2, 1)`, personal, voter)
	expectErr(err, "pk_glint_poll_votes")
	_, err = pool.Exec(ctx, `INSERT INTO publishing.glint_poll_votes (glint_id, user_id, position) VALUES ($1, $2, 7)`, personal, id())
	expectErr(err, "fk_glint_poll_votes_option")

	// The surface list query uses its partial index (plan shape, tiny table:
	// enable_seqscan off just proves the predicate matches).
	if _, err := pool.Exec(ctx, `SET enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	var plan strings.Builder
	rows, err := pool.Query(ctx, `EXPLAIN SELECT id FROM publishing.glints
		WHERE state = 'PUBLISHED' AND origin_type = 'CHANNEL' AND channel_id = $1
		ORDER BY published_at DESC, id DESC LIMIT 20`, channel)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var line string
		_ = rows.Scan(&line)
		plan.WriteString(line + "\n")
	}
	rows.Close()
	if !strings.Contains(plan.String(), "idx_glints_channel_published") {
		t.Fatalf("channel list does not use its partial index:\n%s", plan.String())
	}
}
