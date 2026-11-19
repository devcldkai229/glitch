package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/domain/preference"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const prefCols = `id, user_id, community_id, channel_id, scope_type, mute_until, mentions_only, deliver_in_app,
	deliver_email, quiet_hours, digest_mode, created_at, updated_at, version`

func scanPref(row pgx.Row) (preference.Preference, error) {
	var p preference.Preference
	var scope, digest string
	var quiet []byte
	err := row.Scan(&p.ID, &p.UserID, &p.CommunityID, &p.ChannelID, &scope, &p.MuteUntil, &p.MentionsOnly,
		&p.DeliverInApp, &p.DeliverEmail, &quiet, &digest, &p.CreatedAt, &p.UpdatedAt, &p.Version)
	p.ScopeType, p.DigestMode, p.QuietHours = preference.ScopeType(scope), preference.DigestMode(digest), quiet
	return p, err
}

func collectPrefs(rows pgx.Rows) ([]preference.Preference, error) {
	defer rows.Close()
	var out []preference.Preference
	for rows.Next() {
		p, err := scanPref(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ForRecipientsSQL is §4.2: each branch names the full key of
// uq_notification_preferences_scope (user_id, scope_type, community_id,
// channel_id), so at most three rows per user are read.
const ForRecipientsSQL = `SELECT ` + prefCols + ` FROM notification.notification_preferences
	WHERE user_id = ANY($1)
	  AND (scope_type = 'GLOBAL'
	       OR (scope_type = 'COMMUNITY' AND community_id = $2)
	       OR (scope_type = 'CHANNEL' AND community_id = $2 AND channel_id = $3))`

// ForRecipients implements ports.PreferenceStore.
func (s *Store) ForRecipients(ctx context.Context, userIDs []uuid.UUID, communityID, channelID *uuid.UUID) ([]preference.Preference, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, ForRecipientsSQL, userIDs, communityID, channelID)
	if err != nil {
		return nil, fmt.Errorf("postgres: preferences: %w", err)
	}
	return collectPrefs(rows)
}

// ListForUser implements ports.PreferenceStore.
func (s *Store) ListForUser(ctx context.Context, userID uuid.UUID, communityID *uuid.UUID, limit int) ([]preference.Preference, error) {
	var rows pgx.Rows
	var err error
	if communityID != nil {
		rows, err = s.pool.Query(ctx, `SELECT `+prefCols+` FROM notification.notification_preferences
			WHERE user_id = $1 AND (scope_type = 'GLOBAL' OR community_id = $2)
			ORDER BY scope_type, community_id, channel_id LIMIT $3`, userID, communityID, limit)
	} else {
		rows, err = s.pool.Query(ctx, `SELECT `+prefCols+` FROM notification.notification_preferences
			WHERE user_id = $1 ORDER BY scope_type, community_id, channel_id LIMIT $2`, userID, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: list preferences: %w", err)
	}
	return collectPrefs(rows)
}

// UpsertSQL creates or (with a matching version) updates one scope row.
// $14 = has expected version, $15 = expected version. A create that meets an
// existing row, or an update with a stale version, returns no row.
const UpsertSQL = `
	INSERT INTO notification.notification_preferences AS p (id, user_id, community_id, channel_id, scope_type,
	    mute_until, mentions_only, deliver_in_app, deliver_email, quiet_hours, digest_mode, created_at, updated_at, version)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, 1)
	ON CONFLICT ON CONSTRAINT uq_notification_preferences_scope DO UPDATE
	   SET mute_until = EXCLUDED.mute_until, mentions_only = EXCLUDED.mentions_only,
	       deliver_in_app = EXCLUDED.deliver_in_app, deliver_email = EXCLUDED.deliver_email,
	       quiet_hours = EXCLUDED.quiet_hours, digest_mode = EXCLUDED.digest_mode,
	       updated_at = EXCLUDED.updated_at, version = p.version + 1
	 WHERE $14 AND p.version = $15
	RETURNING ` + prefCols

// Upsert implements ports.PreferenceStore.
func (s *Store) Upsert(ctx context.Context, p preference.Preference, expectedVersion *int64, maxRows int, now time.Time) (preference.Preference, error) {
	var out preference.Preference
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if expectedVersion == nil && maxRows > 0 {
			// Serializes one user's creates so the cap check cannot race.
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('notif_pref:' || $1::text, 0))`, p.UserID); err != nil {
				return err
			}
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM notification.notification_preferences WHERE user_id = $1`, p.UserID).Scan(&n); err != nil {
				return err
			}
			if n >= maxRows {
				return ports.ErrLimit
			}
		}
		var quiet any
		if len(p.QuietHours) > 0 {
			quiet = string(p.QuietHours)
		}
		var v int64
		if expectedVersion != nil {
			v = *expectedVersion
		}
		r, err := scanPref(tx.QueryRow(ctx, UpsertSQL, uuid.Must(uuid.NewV7()), p.UserID, p.CommunityID, p.ChannelID,
			string(p.ScopeType), p.MuteUntil, p.MentionsOnly, p.DeliverInApp, p.DeliverEmail, quiet,
			string(p.DigestMode), now, now, expectedVersion != nil, v))
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrVersion
		}
		if err != nil {
			return err
		}
		if expectedVersion != nil && r.Version == 1 {
			// If-Match on a row that did not exist: the insert happened, which
			// the caller did not ask for. Undo by failing the transaction.
			return ports.ErrVersion
		}
		out = r
		return nil
	})
	if err != nil && !errors.Is(err, ports.ErrVersion) && !errors.Is(err, ports.ErrLimit) {
		return preference.Preference{}, fmt.Errorf("postgres: upsert preference: %w", err)
	}
	return out, err
}

// Delete implements ports.PreferenceStore.
func (s *Store) Delete(ctx context.Context, userID uuid.UUID, scope preference.ScopeType, communityID, channelID *uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM notification.notification_preferences
		WHERE user_id = $1 AND scope_type = $2
		  AND community_id IS NOT DISTINCT FROM $3 AND channel_id IS NOT DISTINCT FROM $4`,
		userID, string(scope), communityID, channelID)
	if err != nil {
		return fmt.Errorf("postgres: delete preference: %w", err)
	}
	return nil
}
