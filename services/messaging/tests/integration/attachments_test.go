package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

func uploadedAsset(t *testing.T, repo *postgres.AssetRepo, owner, community uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	id := uuid.Must(uuid.NewV7())
	ok, err := repo.CreateAsset(ctx, ports.NewAsset{
		ID: id, OwnerUserID: owner, CommunityID: community, ObjectKey: "messaging/" + community.String() + "/" + id.String(),
		Bucket: "b", OriginalFilename: "cat.png", ContentType: "image/png", SizeBytes: 10, QuotaPerHour: 1000,
	})
	if err != nil || !ok {
		t.Fatalf("create asset: %v %v", ok, err)
	}
	if moved, err := repo.MarkUploaded(ctx, id, owner); err != nil || !moved {
		t.Fatalf("mark uploaded: %v %v", moved, err)
	}
	return id
}

func TestSendWithAttachmentsAtomic(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	assets := postgres.NewAssetRepo(pool)
	community, channel := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	author, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	send := func(ids ...uuid.UUID) (message.Message, error) {
		return msgs.Send(ctx, ports.SendInput{
			MessageID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()),
			CommunityID: community, ChannelID: channel, AuthorUserID: author, ClientMessageID: uuid.Must(uuid.NewV7()),
			BodyText: "", BodyFormat: message.BodyFormatPlain, AttachmentIDs: ids, Now: time.Now().UTC(),
		})
	}

	a1, a2 := uploadedAsset(t, assets, author, community), uploadedAsset(t, assets, author, community)
	m, err := send(a2, a1) // request order is attachment order
	if err != nil {
		t.Fatal(err)
	}
	dtos, err := msgs.Enrich(ctx, author, []message.Message{m})
	if err != nil {
		t.Fatal(err)
	}
	if got := dtos[0].Attachments; len(got) != 2 || got[0].ID != a2 || got[1].ID != a1 || got[0].Filename != "cat.png" || got[0].ScanState != "PENDING" {
		t.Fatalf("attachments=%+v", got)
	}
	access, err := assets.GetAccess(ctx, a1)
	if err != nil || !access.Attached || access.ChannelID != channel || access.UploadState != "FINALIZED" {
		t.Fatalf("access=%+v err=%v", access, err)
	}

	seqBefore, _ := msgs.LastSeq(ctx, channel)
	outboxBefore := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events`)
	mine := uploadedAsset(t, assets, author, community)
	foreign := uploadedAsset(t, assets, other, community)
	otherCommunity := uploadedAsset(t, assets, author, uuid.Must(uuid.NewV7()))
	for name, ids := range map[string][]uuid.UUID{
		"someone_elses_asset": {mine, foreign},
		"already_attached":    {mine, a1},
		"other_community":     {mine, otherCommunity},
		"unknown_id":          {mine, uuid.Must(uuid.NewV7())},
	} {
		if _, err := send(ids...); !errors.Is(err, ports.ErrAttachmentInvalid) {
			t.Fatalf("%s: err=%v", name, err)
		}
	}
	if seq, _ := msgs.LastSeq(ctx, channel); seq != seqBefore {
		t.Fatalf("failed sends must roll back the sequence (M3): %d → %d", seqBefore, seq)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events`); n != outboxBefore {
		t.Fatal("failed sends must not leave outbox rows")
	}
	if a, _ := assets.GetAccess(ctx, mine); a.UploadState != "UPLOADED" || a.Attached {
		t.Fatalf("rolled-back asset must stay UPLOADED and unattached: %+v", a)
	}

	// Scan verdict of an attached asset is a channel event (rt:ch), emitted once.
	if err := assets.FinishScan(ctx, ports.ScanVerdict{ID: a1, ScanState: "CLEAN"}); err != nil {
		t.Fatal(err)
	}
	if err := assets.FinishScan(ctx, ports.ScanVerdict{ID: a1, ScanState: "CLEAN"}); err != nil {
		t.Fatal(err)
	}
	var n int
	var ch, msgID, state string
	if err := db.QueryRow(`
		SELECT count(*) OVER (), payload->>'channel_id', payload->>'message_id', payload->>'scan_state'
		FROM messaging.outbox_events WHERE event_type = 'attachment.scanned' AND aggregate_id = $1`, a1,
	).Scan(&n, &ch, &msgID, &state); err != nil {
		t.Fatal(err)
	}
	if n != 1 || ch != channel.String() || msgID != m.ID.String() || state != "CLEAN" {
		t.Fatalf("attached scan event: n=%d channel=%s message=%s state=%s", n, ch, msgID, state)
	}
	dtos, _ = msgs.Enrich(ctx, author, []message.Message{m})
	for _, a := range dtos[0].Attachments {
		if a.ID == a1 && a.ScanState != "CLEAN" {
			t.Fatalf("denormalized attachment scan_state=%s", a.ScanState)
		}
	}
}

func TestUploadQuotaAndScannerLease(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	assets := postgres.NewAssetRepo(pool)
	owner, community := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	t.Run("hourly_quota", func(t *testing.T) {
		u := uuid.Must(uuid.NewV7())
		for i := 0; i < 4; i++ {
			id := uuid.Must(uuid.NewV7())
			ok, err := assets.CreateAsset(ctx, ports.NewAsset{
				ID: id, OwnerUserID: u, CommunityID: community, ObjectKey: "q/" + id.String(), Bucket: "b",
				OriginalFilename: "x", ContentType: "text/plain", SizeBytes: 1, QuotaPerHour: 3,
			})
			if err != nil || ok != (i < 3) {
				t.Fatalf("upload %d: ok=%v err=%v", i, ok, err)
			}
		}
	})

	t.Run("lease_skips_initiated_and_leased_then_finish", func(t *testing.T) {
		initiated := uuid.Must(uuid.NewV7())
		if ok, err := assets.CreateAsset(ctx, ports.NewAsset{
			ID: initiated, OwnerUserID: owner, CommunityID: community, ObjectKey: "i/" + initiated.String(), Bucket: "b",
			OriginalFilename: "x", ContentType: "image/png", SizeBytes: 1, QuotaPerHour: 100,
		}); err != nil || !ok {
			t.Fatal(err)
		}
		ready := uploadedAsset(t, assets, owner, community)

		jobs, err := assets.LeaseScanJobs(ctx, 50, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if len(jobs) != 1 || jobs[0].ID != ready || jobs[0].Attempts != 1 {
			t.Fatalf("lease must take only UPLOADED/FINALIZED PENDING: %+v", jobs)
		}
		if again, _ := assets.LeaseScanJobs(ctx, 50, time.Minute); len(again) != 0 {
			t.Fatalf("leased job must not be handed out twice: %+v", again)
		}
		w, h := int32(64), int32(32)
		if err := assets.FinishScan(ctx, ports.ScanVerdict{ID: ready, ScanState: "CLEAN", WidthPx: &w, HeightPx: &h}); err != nil {
			t.Fatal(err)
		}
		var state string
		var width int32
		var lease *time.Time
		if err := db.QueryRow(`SELECT scan_state, width_px, scan_lease_until FROM messaging.uploaded_assets WHERE id=$1`, ready).Scan(&state, &width, &lease); err != nil {
			t.Fatal(err)
		}
		if state != "CLEAN" || width != 64 || lease != nil {
			t.Fatalf("finish: state=%s width=%d lease=%v", state, width, lease)
		}
		// Unattached: the event has no channel and names the uploader (relay → rt:user).
		var evOwner string
		var hasChannel bool
		var w64 int64
		if err := db.QueryRow(`
			SELECT payload->>'owner_user_id', payload ? 'channel_id', (payload->>'width_px')::bigint
			FROM messaging.outbox_events WHERE event_type = 'attachment.scanned' AND aggregate_id = $1`, ready,
		).Scan(&evOwner, &hasChannel, &w64); err != nil {
			t.Fatal(err)
		}
		if evOwner != ownerID(t, db, ready) || hasChannel || w64 != 64 {
			t.Fatalf("unattached scan event: owner=%s channel=%v width=%d", evOwner, hasChannel, w64)
		}
		// Expired lease is re-offered (crashed scanner).
		stale := uploadedAsset(t, assets, owner, community)
		if _, err := assets.LeaseScanJobs(ctx, 50, time.Minute); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`UPDATE messaging.uploaded_assets SET scan_lease_until = now() - interval '1 second' WHERE id=$1`, stale); err != nil {
			t.Fatal(err)
		}
		jobs, _ = assets.LeaseScanJobs(ctx, 50, time.Minute)
		if len(jobs) != 1 || jobs[0].ID != stale || jobs[0].Attempts != 2 {
			t.Fatalf("expired lease must be retried with attempts+1: %+v", jobs)
		}
	})
}

func TestExplainAttachmentQueries(t *testing.T) {
	pool, db := migrated(t)
	assets := postgres.NewAssetRepo(pool)
	owner, community := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	id := uploadedAsset(t, assets, owner, community)
	// Realistic cardinality: 20 messages × 10 attachments, so the planner prices
	// asset_id lookups like production instead of an empty table.
	msgs := postgres.NewMessageRepo(pool)
	channel := uuid.Must(uuid.NewV7())
	for i := 0; i < 20; i++ {
		ids := make([]uuid.UUID, 10)
		for j := range ids {
			ids[j] = uploadedAsset(t, assets, owner, community)
		}
		if _, err := msgs.Send(context.Background(), ports.SendInput{
			MessageID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()), CommunityID: community,
			ChannelID: channel, AuthorUserID: owner, ClientMessageID: uuid.Must(uuid.NewV7()),
			BodyFormat: message.BodyFormatPlain, AttachmentIDs: ids, Now: time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tbl := range []string{"uploaded_assets", "message_attachments", "messages"} {
		if _, err := db.Exec(`ANALYZE messaging.` + tbl); err != nil {
			t.Fatal(err)
		}
	}
	ids := "{" + uuid.Must(uuid.NewV7()).String() + "}"
	cases := []struct {
		name     string
		sql      string
		args     []any
		mustHave string
	}{
		{"create_asset_quota", postgres.CreateAssetSQL, []any{uuid.Must(uuid.NewV7()), owner, community, "k/" + uuid.NewString(), "b", "x.png", "image/png", int64(1), 50, nil}, "idx_uploaded_assets_owner_created"},
		{"asset_access", postgres.GetAssetAccessSQL, []any{id}, "idx_message_attachments_asset_id"},
		{"lease_scan_jobs", postgres.LeaseScanJobsSQL, []any{20, 60.0}, "idx_uploaded_assets_scan_pending"},
		{"finish_scan", postgres.FinishScanSQL, []any{id, "CLEAN", nil, nil, uuid.Must(uuid.NewV7())}, "idx_message_attachments_asset_id"},
		{"enrich_attachments", postgres.EnrichAttachmentsSQL, []any{ids}, "uq_message_attachments_message_asset"},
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
			rows, err := tx.Query(`EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT) `+tc.sql, tc.args...)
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
			if strings.Contains(plan.String(), "Seq Scan") {
				t.Fatalf("unexpected Seq Scan:\n%s", plan.String())
			}
			if !strings.Contains(plan.String(), tc.mustHave) {
				t.Fatalf("plan must use %s:\n%s", tc.mustHave, plan.String())
			}
			t.Logf("%s:\n%s", tc.name, plan.String())
		})
	}
}

func ownerID(t *testing.T, db *sql.DB, asset uuid.UUID) string {
	t.Helper()
	var id string
	if err := db.QueryRow(`SELECT owner_user_id::text FROM messaging.uploaded_assets WHERE id = $1`, asset).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
