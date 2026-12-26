package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres/models"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Account erasure saga (DELETION.md). Every state change, its outbox event
// and the NOTIFY for the relay commit in one transaction.

// ErasureServices must each confirm erasure before the profile is DELETED.
var ErasureServices = []string{"messaging", "community", "notification", "subscription"}

// ErrDeletionNotCancellable: the request already started processing.
var ErrDeletionNotCancellable = errors.New("postgres: deletion request can no longer be cancelled")

// Event types written by the saga.
const (
	EventDeletionCancelled = "identity.user.deletion_cancelled"
	EventDeletionStarted   = "identity.user.deletion_started"
	EventUserDeleted       = "identity.user.deleted"
)

// DeletedDisplayName replaces the display name of an erased account.
const DeletedDisplayName = "Người dùng đã xoá"

// ErasurePayload is the body of the saga events.
type ErasurePayload struct {
	UserID     uuid.UUID `json:"user_id"`
	RequestID  uuid.UUID `json:"request_id"`
	Services   []string  `json:"services,omitempty"`
	Attempt    int       `json:"attempt,omitempty"`
	OccurredAt time.Time `json:"occurred_at"`
}

func noRows(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// DueDeletion is a request claimed by a worker.
type DueDeletion struct {
	ID     uuid.UUID
	UserID uuid.UUID
}

func writeErasureEvent(tx *gorm.DB, eventType string, p ErasurePayload) error {
	body, err := json.Marshal(p)
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if err := tx.Exec(`
		INSERT INTO identity.outbox_events
		    (event_id, aggregate_type, aggregate_id, event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		VALUES (?, 'account_deletion_requests', ?, ?, 1, ?, ?, ?::jsonb, ?, ?)`,
		id, p.RequestID, eventType, p.OccurredAt, p.OccurredAt, string(body), p.OccurredAt, traceOf(tx.Statement.Context)).Error; err != nil {
		return fmt.Errorf("postgres: insert %s: %w", eventType, err)
	}
	return tx.Exec(`SELECT pg_notify('identity_outbox', '')`).Error
}

// Cancel withdraws the user's open request while it is still in its grace
// period and restores the profile to ACTIVE.
func (r *DeletionRepo) Cancel(ctx context.Context, userID uuid.UUID, now time.Time) (accountdeletion.Request, error) {
	var out accountdeletion.Request
	err := r.db.Gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var id uuid.UUID
		var state string
		row := tx.Raw(`
			SELECT id, state FROM identity.account_deletion_requests
			 WHERE user_id = ? AND state IN ('REQUESTED', 'SCHEDULED', 'PROCESSING', 'PAUSED_LEGAL_HOLD')
			 FOR UPDATE`, userID).Row()
		if err := row.Scan(&id, &state); err != nil {
			return noRows(err)
		}
		if !accountdeletion.CanTransition(accountdeletion.State(state), accountdeletion.StateCancelled) {
			return ErrDeletionNotCancellable
		}
		if err := tx.Exec(`
			UPDATE identity.account_deletion_requests
			   SET state = 'CANCELLED', cancelled_at = ?, updated_at = ?, version = version + 1,
			       lease_owner = NULL, lease_until = NULL
			 WHERE id = ?`, now, now, id).Error; err != nil {
			return err
		}
		if err := tx.Exec(`
			UPDATE identity.user_profiles
			   SET status = 'ACTIVE', status_changed_at = ?, updated_at = ?, version = version + 1
			 WHERE id = ? AND status = 'DELETION_PENDING'`, now, now, userID).Error; err != nil {
			return err
		}
		if err := writeErasureEvent(tx, EventDeletionCancelled, ErasurePayload{UserID: userID, RequestID: id, OccurredAt: now}); err != nil {
			return err
		}
		var m models.AccountDeletionRequest
		if err := tx.Select(deletionColumns).Where("id = ?", id).First(&m).Error; err != nil {
			return err
		}
		out = DeletionRequestFromModel(m)
		return nil
	})
	if err != nil {
		return accountdeletion.Request{}, err
	}
	return out, nil
}

// ClaimDue leases up to limit SCHEDULED requests whose grace period ended.
// Rows on legal hold are never claimed. The lease survives worker crashes:
// another worker may take the row once lease_until passes.
func (r *DeletionRepo) ClaimDue(ctx context.Context, owner string, now time.Time, lease time.Duration, limit int) ([]DueDeletion, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := r.db.Pool.Query(ctx, `
		UPDATE identity.account_deletion_requests d
		   SET lease_owner = $1, lease_until = $2
		  FROM (SELECT id FROM identity.account_deletion_requests
		         WHERE state = 'SCHEDULED' AND legal_hold = false AND scheduled_for <= $3
		           AND (lease_until IS NULL OR lease_until < $3)
		         ORDER BY scheduled_for
		         LIMIT $4
		         FOR UPDATE SKIP LOCKED) due
		 WHERE d.id = due.id
		RETURNING d.id, d.user_id`, owner, now.Add(lease), now, limit)
	if err != nil {
		return nil, fmt.Errorf("postgres: claim due deletions: %w", err)
	}
	defer rows.Close()
	var out []DueDeletion
	for rows.Next() {
		var d DueDeletion
		if err := rows.Scan(&d.ID, &d.UserID); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Start moves a leased request to PROCESSING, creates one PENDING step per
// owning service and emits identity.user.deletion_started. ok=false when the
// lease was lost, the request was cancelled or a legal hold was set.
func (r *DeletionRepo) Start(ctx context.Context, d DueDeletion, owner string, now time.Time) (bool, error) {
	ok := false
	err := r.db.Gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Exec(`
			UPDATE identity.account_deletion_requests
			   SET state = 'PROCESSING', started_at = ?, last_emitted_at = ?, attempts = attempts + 1,
			       lease_owner = NULL, lease_until = NULL, updated_at = ?, version = version + 1
			 WHERE id = ? AND state = 'SCHEDULED' AND legal_hold = false AND lease_owner = ?`,
			now, now, now, d.ID, owner)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return nil
		}
		for _, svc := range ErasureServices {
			if err := tx.Exec(`
				INSERT INTO identity.account_deletion_steps (request_id, service, status, updated_at)
				VALUES (?, ?, 'PENDING', ?) ON CONFLICT DO NOTHING`, d.ID, svc, now).Error; err != nil {
				return err
			}
		}
		ok = true
		return writeErasureEvent(tx, EventDeletionStarted, ErasurePayload{
			UserID: d.UserID, RequestID: d.ID, Services: ErasureServices, Attempt: 1, OccurredAt: now,
		})
	})
	return ok, err
}

// ReemitStale re-publishes deletion_started (consumers are idempotent) for
// PROCESSING requests that still have pending steps after `every`, and fails
// the request after maxAttempts emissions so an operator can look at it.
func (r *DeletionRepo) ReemitStale(ctx context.Context, now time.Time, every time.Duration, maxAttempts int) (reemitted, failed int, err error) {
	cutoff := now.Add(-every)
	err = r.db.Gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Exec(`
			UPDATE identity.account_deletion_requests
			   SET state = 'FAILED', failure_code = 'erasure_timeout', updated_at = ?, version = version + 1
			 WHERE state = 'PROCESSING' AND attempts >= ? AND last_emitted_at < ?`, now, maxAttempts, cutoff)
		if res.Error != nil {
			return res.Error
		}
		failed = int(res.RowsAffected)

		type stale struct {
			ID       uuid.UUID
			UserID   uuid.UUID
			Attempts int
		}
		var rows []stale
		if err := tx.Raw(`
			SELECT id, user_id, attempts FROM identity.account_deletion_requests
			 WHERE state = 'PROCESSING' AND attempts < ? AND last_emitted_at < ?
			 ORDER BY last_emitted_at
			 LIMIT 50
			 FOR UPDATE SKIP LOCKED`, maxAttempts, cutoff).Scan(&rows).Error; err != nil {
			return err
		}
		for _, s := range rows {
			var pending []string
			if err := tx.Raw(`SELECT service FROM identity.account_deletion_steps
			                   WHERE request_id = ? AND status = 'PENDING' ORDER BY service`, s.ID).
				Scan(&pending).Error; err != nil {
				return err
			}
			if err := tx.Exec(`
				UPDATE identity.account_deletion_requests
				   SET attempts = attempts + 1, last_emitted_at = ?, updated_at = ?
				 WHERE id = ?`, now, now, s.ID).Error; err != nil {
				return err
			}
			if err := writeErasureEvent(tx, EventDeletionStarted, ErasurePayload{
				UserID: s.UserID, RequestID: s.ID, Services: pending, Attempt: s.Attempts + 1, OccurredAt: now,
			}); err != nil {
				return err
			}
			reemitted++
		}
		return nil
	})
	return reemitted, failed, err
}

// CompleteStep records one service's confirmation. When it was the last
// pending step the request becomes COMPLETED, the profile is anonymised and
// marked DELETED (deleted_at frees the handle), the user's own identity rows
// are removed and identity.user.deleted is emitted. Replays are no-ops.
// The local credentials go too (security review 2026-12-06): the auth
// account (email, password hash) is deleted, which cascades to its Google
// links, refresh tokens, codes and login counters, so the erased user can
// neither sign in nor refresh, and the email becomes free again.
func (r *DeletionRepo) CompleteStep(ctx context.Context, requestID uuid.UUID, service string, now time.Time) (finalized bool, userID uuid.UUID, err error) {
	err = r.db.Gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var state string
		row := tx.Raw(`SELECT state, user_id FROM identity.account_deletion_requests WHERE id = ? FOR UPDATE`, requestID).Row()
		if err := row.Scan(&state, &userID); err != nil {
			return noRows(err)
		}
		if state != string(accountdeletion.StateProcessing) {
			return nil // already finalized, cancelled or failed: nothing to do
		}
		if err := tx.Exec(`
			UPDATE identity.account_deletion_steps
			   SET status = 'DONE', completed_at = ?, updated_at = ?
			 WHERE request_id = ? AND service = ? AND status = 'PENDING'`, now, now, requestID, service).Error; err != nil {
			return err
		}
		var pending int64
		if err := tx.Raw(`SELECT count(*) FROM identity.account_deletion_steps WHERE request_id = ? AND status = 'PENDING'`, requestID).
			Scan(&pending).Error; err != nil {
			return err
		}
		if pending > 0 {
			return nil
		}
		if err := tx.Exec(`
			UPDATE identity.account_deletion_requests
			   SET state = 'COMPLETED', processed_at = ?, updated_at = ?, version = version + 1
			 WHERE id = ?`, now, now, requestID).Error; err != nil {
			return err
		}
		// The auth account id is the profile's subject for Identity-issued
		// tokens (GL-ADR-065); other subjects are not UUIDs and match nothing.
		if err := tx.Exec(`
			DELETE FROM identity.auth_accounts WHERE id = (
			    SELECT CASE WHEN oidc_subject ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
			                THEN oidc_subject::uuid END
			      FROM identity.user_profiles WHERE id = ?)`, userID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`
			UPDATE identity.user_profiles
			   SET status = ?, status_changed_at = ?, deleted_at = ?, display_name = ?,
			       bio = NULL, avatar_object_key = NULL, avatar_kind = 'NONE', avatar_style = NULL, avatar_seed = NULL,
			       locale = NULL, timezone = NULL, profile_visibility = 'PRIVATE',
			       updated_at = ?, version = version + 1
			 WHERE id = ?`, string(userprofile.UserStatusDeleted), now, now, DeletedDisplayName, now, userID).Error; err != nil {
			return err
		}
		for _, q := range []string{
			`DELETE FROM identity.user_topic_interests WHERE user_id = ?`,
			`DELETE FROM identity.user_blocks WHERE blocker_user_id = ?`,
			`DELETE FROM identity.user_follows WHERE follower_id = ?`,
			`DELETE FROM identity.user_follows WHERE followee_id = ?`,
			`DELETE FROM identity.user_sessions_audit WHERE user_id = ?`,
			`DELETE FROM identity.user_preferences WHERE user_id = ?`,
		} {
			if err := tx.Exec(q, userID).Error; err != nil {
				return err
			}
		}
		finalized = true
		return writeErasureEvent(tx, EventUserDeleted, ErasurePayload{UserID: userID, RequestID: requestID, OccurredAt: now})
	})
	return finalized, userID, err
}
