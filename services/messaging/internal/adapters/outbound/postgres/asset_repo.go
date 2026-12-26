package postgres

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Exported so integration tests EXPLAIN the exact statements.
const (
	// CreateAssetSQL (#23): insert + hourly quota in one statement. The quota count
	// walks idx_uploaded_assets_owner_created (owner_user_id, created_at DESC) and
	// stops at $9 rows (bounded), never a full count.
	CreateAssetSQL = `
		INSERT INTO messaging.uploaded_assets (id, owner_user_id, community_id, object_key, storage_bucket,
		    original_filename, content_type, size_bytes, scan_state, upload_state, direct_conversation_id)
		SELECT $1, $2, $3, $4, $5, $6, $7, $8, 'PENDING', 'INITIATED', $10
		WHERE (SELECT count(*) FROM (
		          SELECT 1 FROM messaging.uploaded_assets
		          WHERE owner_user_id = $2 AND created_at > now() - interval '1 hour'
		          LIMIT $9) q) < $9
		RETURNING id`

	// GetAssetAccessSQL (#25): asset by PK, its message through
	// idx_message_attachments_asset_id, the message by PK — one round trip.
	GetAssetAccessSQL = `
		SELECT u.owner_user_id, u.object_key, COALESCE(u.content_type, ''), COALESCE(u.original_filename, ''),
		       u.scan_state, u.upload_state, COALESCE(u.size_bytes, 0),
		       m.channel_id, m.status, m.author_user_id, m.moderation_state
		FROM messaging.uploaded_assets u
		LEFT JOIN LATERAL (
		    SELECT msg.channel_id, msg.status, msg.author_user_id, msg.moderation_state
		    FROM messaging.message_attachments a
		    JOIN messaging.messages msg ON msg.id = a.message_id
		    WHERE a.asset_id = u.id
		    LIMIT 1) m ON true
		WHERE u.id = $1 AND u.deleted_at IS NULL`

	// LeaseScanJobsSQL (scanner): ordered walk of the partial index
	// idx_uploaded_assets_scan_pending (created_at) WHERE scan_state = 'PENDING',
	// SKIP LOCKED so several scanners never take the same row; the lease replaces a
	// transaction held across the S3 read. id = ANY(ARRAY(...)) makes the update a
	// PK probe per claimed row whatever join the planner would otherwise pick.
	LeaseScanJobsSQL = `
		UPDATE messaging.uploaded_assets
		   SET scan_lease_until = now() + make_interval(secs => $2), scan_attempts = scan_attempts + 1
		 WHERE id = ANY (ARRAY(
		        SELECT id FROM messaging.uploaded_assets
		        WHERE scan_state = 'PENDING' AND upload_state IN ('UPLOADED', 'FINALIZED')
		          AND (scan_lease_until IS NULL OR scan_lease_until < now())
		        ORDER BY created_at
		        LIMIT $1
		        FOR UPDATE SKIP LOCKED))
		RETURNING id, object_key, COALESCE(content_type, ''), scan_attempts`

	// FinishScanSQL: verdict on the asset, its denormalized attachment rows and the
	// attachment.scanned outbox event in ONE statement (1 RTT, atomic):
	//   - a:   guarded PENDING → verdict by PK (a replayed lease is a no-op, no event);
	//   - att: attachment rows via idx_message_attachments_asset_id;
	//   - m:   the owning message by PK (channel/community for rt:ch routing);
	//   - ob/n: event + relay NOTIFY. Unattached assets carry no channel_id and
	//     route to rt:user:{owner_user_id} (only the uploader can see them).
	FinishScanSQL = `
		WITH a AS (
		    UPDATE messaging.uploaded_assets
		       SET scan_state = $2, width_px = COALESCE($3, width_px), height_px = COALESCE($4, height_px),
		           scan_lease_until = NULL, version = version + 1, updated_at = now()
		     WHERE id = $1 AND scan_state = 'PENDING'
		    RETURNING id, owner_user_id, width_px, height_px, version
		), att AS (
		    UPDATE messaging.message_attachments
		       SET scan_state = $2, version = version + 1, updated_at = now()
		     WHERE asset_id IN (SELECT id FROM a)
		    RETURNING message_id
		), m AS (
		    SELECT msg.id, msg.channel_id, msg.community_id
		    FROM messaging.messages msg
		    WHERE msg.id = (SELECT message_id FROM att LIMIT 1)
		), ob AS (
		    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at)
		    SELECT $5, 'asset', a.id, a.version, 'attachment.scanned', 1, now(), now(),
		           jsonb_strip_nulls(jsonb_build_object(
		               'asset_id', a.id, 'owner_user_id', a.owner_user_id, 'scan_state', $2::text,
		               'width_px', a.width_px, 'height_px', a.height_px,
		               'message_id', m.id, 'channel_id', m.channel_id, 'community_id', m.community_id)),
		           now()
		    FROM a LEFT JOIN m ON true
		    RETURNING 1
		), n AS (
		    SELECT pg_notify('messaging_outbox', '') FROM ob
		)
		SELECT count(*) FROM n`

	// FinalizeAttachmentsSQL runs in the send pipeline: only the author's UPLOADED,
	// not-yet-attached assets of this community become FINALIZED and are attached
	// in request order. Fewer rows than ids ($7) raises ATTACHMENT_INVALID, which
	// aborts the whole send batch (seq included).
	FinalizeAttachmentsSQL = `
		WITH f AS (
		    UPDATE messaging.uploaded_assets
		       SET upload_state = 'FINALIZED', version = version + 1, updated_at = $5
		     WHERE id = ANY($1) AND owner_user_id = $2
		       -- Same scope as the message: the community, or the DM ($8).
		       AND community_id IS NOT DISTINCT FROM $3 AND direct_conversation_id IS NOT DISTINCT FROM $8
		       AND upload_state = 'UPLOADED' AND deleted_at IS NULL
		    RETURNING id, original_filename, content_type, scan_state)
		, ins AS (
		    INSERT INTO messaging.message_attachments (id, message_id, asset_id, position,
		    filename_snapshot, mime_snapshot, scan_state, created_at, updated_at)
		SELECT u.att_id, $4, f.id, (u.pos - 1)::smallint, f.original_filename, f.content_type, f.scan_state, $5, $5
		    FROM unnest($1::uuid[], $6::uuid[]) WITH ORDINALITY AS u(asset_id, att_id, pos)
		    JOIN f ON f.id = u.asset_id
		    RETURNING 1)
		SELECT messaging.assert_true((SELECT count(*) FROM ins) = $7, 'ATTACHMENT_INVALID')`
)

// EnrichAttachmentsSQL loads attachment metadata for a history page (plan §5.2).
const EnrichAttachmentsSQL = `
	SELECT a.message_id, a.position, u.id, COALESCE(u.original_filename, ''), COALESCE(u.content_type, ''),
	       COALESCE(u.size_bytes, 0), u.width_px, u.height_px, u.scan_state
	FROM messaging.message_attachments a
	JOIN messaging.uploaded_assets u ON u.id = a.asset_id
	WHERE a.message_id = ANY($1)`

func scanEnrichAttachments(br pgx.BatchResults) (map[uuid.UUID][]ports.AttachmentDTO, error) {
	rows, err := br.Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]ports.AttachmentDTO{}
	for rows.Next() {
		var mid uuid.UUID
		var a ports.AttachmentDTO
		if err := rows.Scan(&mid, &a.Position, &a.ID, &a.Filename, &a.ContentType, &a.SizeBytes,
			&a.WidthPx, &a.HeightPx, &a.ScanState); err != nil {
			return nil, err
		}
		out[mid] = append(out[mid], a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, as := range out { // ≤ asset.MaxPerMessage per message
		sort.Slice(as, func(i, j int) bool { return as[i].Position < as[j].Position })
	}
	return out, nil
}

// AssetRepo implements ports.AssetRepository.
type AssetRepo struct {
	pool *pgxpool.Pool
}

// NewAssetRepo constructs an AssetRepo.
func NewAssetRepo(pool *pgxpool.Pool) *AssetRepo { return &AssetRepo{pool: pool} }

var _ ports.AssetRepository = (*AssetRepo)(nil)

// CreateAsset implements ports.AssetRepository.
func (r *AssetRepo) CreateAsset(ctx context.Context, a ports.NewAsset) (bool, error) {
	var id uuid.UUID
	err := r.pool.QueryRow(ctx, CreateAssetSQL,
		a.ID, a.OwnerUserID, communityPtr(a.CommunityID), a.ObjectKey, a.Bucket, a.OriginalFilename, a.ContentType, a.SizeBytes, a.QuotaPerHour,
		communityPtr(a.DirectConversationID),
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// GetForComplete implements ports.AssetRepository (PK + owner: another user's asset is not found).
func (r *AssetRepo) GetForComplete(ctx context.Context, assetID, ownerID uuid.UUID) (ports.AssetForComplete, error) {
	var out ports.AssetForComplete
	err := r.pool.QueryRow(ctx, `
		SELECT object_key, COALESCE(content_type, ''), COALESCE(size_bytes, 0), upload_state,
		       direct_conversation_id IS NOT NULL
		FROM messaging.uploaded_assets
		WHERE id = $1 AND owner_user_id = $2 AND deleted_at IS NULL`, assetID, ownerID,
	).Scan(&out.ObjectKey, &out.ContentType, &out.SizeBytes, &out.UploadState, &out.Direct)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.AssetForComplete{}, ports.ErrNotFound
	}
	return out, err
}

// MarkUploaded implements ports.AssetRepository (guarded transition, no lost update).
func (r *AssetRepo) MarkUploaded(ctx context.Context, assetID, ownerID uuid.UUID) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE messaging.uploaded_assets
		   SET upload_state = 'UPLOADED', version = version + 1, updated_at = now()
		 WHERE id = $1 AND owner_user_id = $2 AND upload_state = 'INITIATED'`, assetID, ownerID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// GetAccess implements ports.AssetRepository.
func (r *AssetRepo) GetAccess(ctx context.Context, assetID uuid.UUID) (ports.AssetAccess, error) {
	var out ports.AssetAccess
	var channelID, author *uuid.UUID
	var status, modState *string
	err := r.pool.QueryRow(ctx, GetAssetAccessSQL, assetID).Scan(
		&out.OwnerUserID, &out.ObjectKey, &out.ContentType, &out.OriginalFilename,
		&out.ScanState, &out.UploadState, &out.SizeBytes, &channelID, &status, &author, &modState)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.AssetAccess{}, ports.ErrNotFound
	}
	if err != nil {
		return ports.AssetAccess{}, err
	}
	if channelID != nil {
		out.Attached, out.ChannelID = true, *channelID
		out.MessageDeleted = status != nil && *status == "DELETED"
		out.MessageAuthorID = author
		if modState != nil {
			out.MessageModerationState = *modState
		}
	}
	return out, nil
}

// LeaseScanJobs implements ports.AssetRepository.
func (r *AssetRepo) LeaseScanJobs(ctx context.Context, limit int, lease time.Duration) ([]ports.ScanJob, error) {
	rows, err := r.pool.Query(ctx, LeaseScanJobsSQL, limit, lease.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.ScanJob
	for rows.Next() {
		var j ports.ScanJob
		if err := rows.Scan(&j.ID, &j.ObjectKey, &j.ContentType, &j.Attempts); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// FinishScan implements ports.AssetRepository.
func (r *AssetRepo) FinishScan(ctx context.Context, v ports.ScanVerdict) error {
	var emitted int64
	return r.pool.QueryRow(ctx, FinishScanSQL, v.ID, v.ScanState, v.WidthPx, v.HeightPx,
		uuid.Must(uuid.NewV7())).Scan(&emitted)
}

// Lens (AI-9) reads a channel's attachments in two bounded statements.
const (
	// LensAttachmentMessagesSQL walks uq_messages_channel_seq (channel_id,
	// channel_seq) from $2 and keeps active, visible messages with files. The
	// filter is applied on the walk, so a long run of messages without files
	// costs index reads but never more than $3 returned rows.
	LensAttachmentMessagesSQL = `
		SELECT id, channel_seq
		FROM messaging.messages
		WHERE channel_id = $1 AND channel_seq > $2
		  AND status = 'ACTIVE' AND moderation_state = 'VISIBLE' AND attachments_count > 0
		ORDER BY channel_seq
		LIMIT $3`

	// LensAttachmentFilesSQL probes uq_message_attachments_message_asset
	// (message_id, asset_id) for the page's messages, then each asset by PK.
	LensAttachmentFilesSQL = `
		SELECT a.message_id, a.asset_id, COALESCE(u.original_filename, a.filename_snapshot, ''),
		       COALESCE(u.content_type, a.mime_snapshot, ''), COALESCE(u.size_bytes, 0), u.scan_state, u.created_at
		FROM messaging.message_attachments a
		JOIN messaging.uploaded_assets u ON u.id = a.asset_id
		WHERE a.message_id = ANY($1) AND u.deleted_at IS NULL
		  AND u.upload_state IN ('UPLOADED', 'FINALIZED')
		ORDER BY a.message_id, a.position`
)

// ChannelAttachments implements lensasset.Reader.
func (r *AssetRepo) ChannelAttachments(ctx context.Context, channelID uuid.UUID, afterSeq int64, limit int) ([]ports.ChannelAttachment, int64, bool, error) {
	rows, err := r.pool.Query(ctx, LensAttachmentMessagesSQL, channelID, afterSeq, limit)
	if err != nil {
		return nil, 0, false, err
	}
	seqs := map[uuid.UUID]int64{}
	ids := make([]uuid.UUID, 0, limit)
	last := afterSeq
	for rows.Next() {
		var id uuid.UUID
		var seq int64
		if err := rows.Scan(&id, &seq); err != nil {
			rows.Close()
			return nil, 0, false, err
		}
		seqs[id], last = seq, seq
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, false, err
	}
	more := len(ids) == limit
	if len(ids) == 0 {
		return nil, last, false, nil
	}
	files, err := r.pool.Query(ctx, LensAttachmentFilesSQL, ids)
	if err != nil {
		return nil, 0, false, err
	}
	defer files.Close()
	var out []ports.ChannelAttachment
	for files.Next() {
		var a ports.ChannelAttachment
		if err := files.Scan(&a.MessageID, &a.AssetID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.ScanState, &a.CreatedAt); err != nil {
			return nil, 0, false, err
		}
		a.ChannelSeq = seqs[a.MessageID]
		out = append(out, a)
	}
	if err := files.Err(); err != nil {
		return nil, 0, false, err
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ChannelSeq < out[j].ChannelSeq })
	return out, last, more, nil
}
