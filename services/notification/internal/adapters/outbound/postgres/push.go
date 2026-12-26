package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/domain/notification"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Mobile push storage (GL-ADR-069). Parameterized SQL: upserts, guarded
// updates and SKIP LOCKED claims (database rule "GORM or SQL").

var _ ports.PushStore = (*Store)(nil)

const deviceCols = `id, user_id, platform, device_label, locale, created_at, last_seen_at`

func scanDevice(row pgx.Row) (ports.PushDevice, error) {
	var d ports.PushDevice
	err := row.Scan(&d.ID, &d.UserID, &d.Platform, &d.Label, &d.Locale, &d.CreatedAt, &d.LastSeenAt)
	return d, err
}

// lockUserDevicesSQL serializes registrations of one user, so concurrent
// PUTs cannot both slip under the cap or deadlock on each other's rows.
const lockUserDevicesSQL = `SELECT pg_advisory_xact_lock(hashtextextended('notification.push_devices:' || $1::text, 0))`

// upsertDeviceSQL: a token registered again refreshes the row. One owned by
// another user moves only when its owner has not used it since $8 (the
// takeover cutoff); otherwise the WHERE leaves it alone and no row returns.
// created_at restarts when the owner changes.
const upsertDeviceSQL = `
	INSERT INTO notification.push_devices AS d (id, user_id, platform, expo_token, device_label, locale,
	    last_seen_at, created_at, updated_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $7, $7)
	ON CONFLICT ON CONSTRAINT uq_push_devices_expo_token DO UPDATE
	   SET created_at = CASE WHEN d.user_id = EXCLUDED.user_id THEN d.created_at ELSE EXCLUDED.created_at END,
	       user_id = EXCLUDED.user_id, platform = EXCLUDED.platform, device_label = EXCLUDED.device_label,
	       locale = EXCLUDED.locale, last_seen_at = EXCLUDED.last_seen_at,
	       updated_at = EXCLUDED.updated_at, version = d.version + 1
	 WHERE d.user_id = EXCLUDED.user_id OR d.last_seen_at < $8
	RETURNING ` + deviceCols

// capDevicesSQL deletes the user's devices beyond the cap, least recently
// seen first (idx_push_devices_user). Their tickets cascade.
const capDevicesSQL = `
	DELETE FROM notification.push_devices
	 WHERE id IN (SELECT id FROM notification.push_devices
	               WHERE user_id = $1
	               ORDER BY last_seen_at DESC, id DESC OFFSET $2)`

// RegisterDevice implements ports.PushStore.
func (s *Store) RegisterDevice(ctx context.Context, d ports.NewPushDevice, maxActive int, takeoverAfter time.Duration, now time.Time) (ports.PushDevice, error) {
	var out ports.PushDevice
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lockUserDevicesSQL, d.UserID); err != nil {
			return err
		}
		var err error
		out, err = scanDevice(tx.QueryRow(ctx, upsertDeviceSQL, d.ID, d.UserID, d.Platform, d.Token, d.Label, d.Locale,
			now, now.Add(-takeoverAfter)))
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrConflict
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, capDevicesSQL, d.UserID, maxActive)
		return err
	})
	if errors.Is(err, ports.ErrConflict) {
		return ports.PushDevice{}, err
	}
	if err != nil {
		return ports.PushDevice{}, fmt.Errorf("postgres: register push device: %w", err)
	}
	return out, nil
}

// ListDevices implements ports.PushStore.
func (s *Store) ListDevices(ctx context.Context, userID uuid.UUID) ([]ports.PushDevice, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+deviceCols+` FROM notification.push_devices
		 WHERE user_id = $1 ORDER BY last_seen_at DESC, id DESC LIMIT 50`, userID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list push devices: %w", err)
	}
	defer rows.Close()
	var out []ports.PushDevice
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: list push devices: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// RemoveDevice implements ports.PushStore.
func (s *Store) RemoveDevice(ctx context.Context, userID, deviceID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM notification.push_devices WHERE id = $1 AND user_id = $2`, deviceID, userID)
	if err != nil {
		return fmt.Errorf("postgres: remove push device: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ports.ErrNotFound
	}
	return nil
}

// RemoveDevices implements ports.PushStore.
func (s *Store) RemoveDevices(ctx context.Context, deviceIDs []uuid.UUID) error {
	if len(deviceIDs) == 0 {
		return nil
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM notification.push_devices WHERE id = ANY($1)`, deviceIDs); err != nil {
		return fmt.Errorf("postgres: remove push devices: %w", err)
	}
	return nil
}

// exhaustPushesSQL fails due deliveries that already used every attempt
// (their last outcome was never written, e.g. the worker kept crashing), so
// a batch can never be sent forever.
const exhaustPushesSQL = `
	UPDATE notification.notification_deliveries d
	   SET state = 'FAILED', next_attempt_at = NULL, last_error_code = 'ATTEMPTS',
	       updated_at = $1, version = d.version + 1
	 WHERE d.state IN ('PENDING', 'RETRYING') AND d.next_attempt_at <= $1 AND d.transport = 'MOBILE_PUSH'
	   AND d.attempt_count >= $2`

// claimPushesSQL leases due MOBILE_PUSH deliveries: next_attempt_at moves past
// the lease so a crashed dispatcher's rows come back by themselves, and the
// attempt is counted before the send (it fences the outcome write). Served by
// idx_notification_deliveries_state_next_attempt.
const claimPushesSQL = `
	WITH due AS (
	    SELECT d.id FROM notification.notification_deliveries d
	     WHERE d.state IN ('PENDING', 'RETRYING') AND d.next_attempt_at <= $1 AND d.transport = 'MOBILE_PUSH'
	       AND d.attempt_count < $4
	     ORDER BY d.next_attempt_at
	     LIMIT $2
	     FOR UPDATE SKIP LOCKED
	), claimed AS (
	    UPDATE notification.notification_deliveries d
	       SET next_attempt_at = $1 + $3 * interval '1 second', attempt_count = d.attempt_count + 1,
	           updated_at = $1, version = d.version + 1
	      FROM due WHERE d.id = due.id
	    RETURNING d.id, d.notification_id, d.attempt_count
	)
	SELECT c.id, c.notification_id, c.attempt_count, n.notification_type, n.recipient_user_id,
	       (n.read_at IS NOT NULL OR n.state = 'CANCELLED')
	  FROM claimed c JOIN notification.notifications n ON n.id = c.notification_id`

// ClaimPushes implements ports.PushStore.
func (s *Store) ClaimPushes(ctx context.Context, now time.Time, lease time.Duration, limit, maxAttempts int) ([]ports.PushJob, error) {
	if _, err := s.pool.Exec(ctx, exhaustPushesSQL, now, maxAttempts); err != nil {
		return nil, fmt.Errorf("postgres: exhaust pushes: %w", err)
	}
	rows, err := s.pool.Query(ctx, claimPushesSQL, now, limit, int64(lease/time.Second), maxAttempts)
	if err != nil {
		return nil, fmt.Errorf("postgres: claim pushes: %w", err)
	}
	var jobs []ports.PushJob
	recipients := map[uuid.UUID][]int{}
	for rows.Next() {
		var j ports.PushJob
		var typ string
		var recipient uuid.UUID
		if err := rows.Scan(&j.DeliveryID, &j.NotificationID, &j.Attempt, &typ, &recipient, &j.Skip); err != nil {
			rows.Close()
			return nil, fmt.Errorf("postgres: claim pushes: %w", err)
		}
		j.Type = notification.Type(typ)
		jobs = append(jobs, j)
		recipients[recipient] = append(recipients[recipient], len(jobs)-1)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: claim pushes: %w", err)
	}
	if len(recipients) == 0 {
		return jobs, nil
	}
	users := make([]uuid.UUID, 0, len(recipients))
	for u := range recipients {
		users = append(users, u)
	}
	// One query for every recipient's devices (no N+1).
	drows, err := s.pool.Query(ctx, `SELECT id, user_id, expo_token, locale FROM notification.push_devices
		 WHERE user_id = ANY($1)`, users)
	if err != nil {
		return nil, fmt.Errorf("postgres: push targets: %w", err)
	}
	defer drows.Close()
	for drows.Next() {
		var t ports.PushTarget
		var user uuid.UUID
		if err := drows.Scan(&t.DeviceID, &user, &t.Token, &t.Locale); err != nil {
			return nil, fmt.Errorf("postgres: push targets: %w", err)
		}
		for _, i := range recipients[user] {
			jobs[i].Targets = append(jobs[i].Targets, t)
		}
	}
	return jobs, drows.Err()
}

// completePushesSQL writes the outcomes, fenced by the attempt seen at claim:
// a worker whose lease expired (another one claimed the row since) changes
// nothing. Tickets are kept only for rows this write owned, and only for
// devices that still exist (FOR KEY SHARE skips one deleted meanwhile
// instead of failing the FK).
const completePushesSQL = `
	WITH upd AS (
	    UPDATE notification.notification_deliveries d
	       SET state = o.state, next_attempt_at = NULLIF(o.next_at, '')::timestamptz,
	           last_error_code = NULLIF(o.err, ''),
	           sent_at = CASE WHEN o.state = 'DELIVERED' THEN $6 ELSE d.sent_at END,
	           updated_at = $6, version = d.version + 1
	      FROM unnest($1::uuid[], $2::text[], $3::text[], $4::text[], $5::int[]) AS o(id, state, next_at, err, attempt)
	     WHERE d.id = o.id AND d.attempt_count = o.attempt AND d.state IN ('PENDING', 'RETRYING')
	    RETURNING d.id
	)
	INSERT INTO notification.push_tickets (ticket_id, device_id, check_after, created_at)
	SELECT t.ticket_id, t.device_id, $7, $6
	  FROM unnest($8::text[], $9::uuid[], $10::uuid[]) AS t(ticket_id, device_id, delivery_id)
	 WHERE t.delivery_id IN (SELECT id FROM upd)
	   AND EXISTS (SELECT 1 FROM notification.push_devices pd WHERE pd.id = t.device_id FOR KEY SHARE)
	ON CONFLICT (ticket_id) DO NOTHING`

// CompletePushes implements ports.PushStore (one statement, so one transaction).
func (s *Store) CompletePushes(ctx context.Context, out []ports.PushOutcome, receiptAt, now time.Time) error {
	if len(out) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(out))
	states, nexts, errs := make([]string, len(out)), make([]string, len(out)), make([]string, len(out))
	attempts := make([]int32, len(out))
	ticketIDs := []string{}
	ticketDevices, ticketDeliveries := []uuid.UUID{}, []uuid.UUID{}
	for i, o := range out {
		ids[i], states[i], errs[i], attempts[i] = o.DeliveryID, o.State, o.ErrorCode, int32(o.Attempt)
		if o.NextAttemptAt != nil {
			nexts[i] = o.NextAttemptAt.UTC().Format(time.RFC3339Nano)
		}
		for _, t := range o.Tickets {
			ticketIDs = append(ticketIDs, t.TicketID)
			ticketDevices = append(ticketDevices, t.DeviceID)
			ticketDeliveries = append(ticketDeliveries, o.DeliveryID)
		}
	}
	if _, err := s.pool.Exec(ctx, completePushesSQL, ids, states, nexts, errs, attempts, now, receiptAt,
		ticketIDs, ticketDevices, ticketDeliveries); err != nil {
		return fmt.Errorf("postgres: complete pushes: %w", err)
	}
	return nil
}

// DueTickets implements ports.PushStore (idx_push_tickets_check_after).
func (s *Store) DueTickets(ctx context.Context, now time.Time, limit int) ([]ports.PushTicket, error) {
	rows, err := s.pool.Query(ctx, `SELECT ticket_id, device_id FROM notification.push_tickets
		 WHERE check_after <= $1 ORDER BY check_after LIMIT $2`, now, limit)
	if err != nil {
		return nil, fmt.Errorf("postgres: due tickets: %w", err)
	}
	defer rows.Close()
	var out []ports.PushTicket
	for rows.Next() {
		var t ports.PushTicket
		if err := rows.Scan(&t.TicketID, &t.DeviceID); err != nil {
			return nil, fmt.Errorf("postgres: due tickets: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteTickets implements ports.PushStore.
func (s *Store) DeleteTickets(ctx context.Context, ticketIDs []string) error {
	if len(ticketIDs) == 0 {
		return nil
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM notification.push_tickets WHERE ticket_id = ANY($1)`, ticketIDs); err != nil {
		return fmt.Errorf("postgres: delete tickets: %w", err)
	}
	return nil
}

// PendingPushes implements ports.PushStore.
func (s *Store) PendingPushes(ctx context.Context) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM notification.notification_deliveries
		 WHERE state IN ('PENDING', 'RETRYING') AND transport = 'MOBILE_PUSH'`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("postgres: pending pushes: %w", err)
	}
	return n, nil
}
