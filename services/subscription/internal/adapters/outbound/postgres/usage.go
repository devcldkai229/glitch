package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Quota (plan §4.4, FR-103, F-037). Every reservation is one transaction:
//  1. upsert the usage_periods row of (subscriber, feature, period) on
//     uq_usage_periods_subscriber_feature_start, refreshing hard_limit from
//     the current entitlement (never below what is already used/reserved, so
//     chk_usage_periods_capacity holds after a mid-period downgrade);
//  2. insert the reservation; uq_usage_reservations_operation_key makes a retry
//     of the same operation a replay, not a second reservation;
//  3. guarded UPDATE reserved = reserved + units WHERE it still fits. The row
//     lock serializes concurrent reservations and the guard is re-evaluated on
//     the latest row, so N parallel requests never pass hard_limit.
const (
	upsertPeriodSQL = `
		INSERT INTO subscription.usage_periods (id, subscriber_type, subscriber_id, feature_key,
		    period_start, period_end, hard_limit, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
		ON CONFLICT (subscriber_type, subscriber_id, feature_key, period_start) DO UPDATE
		   SET hard_limit = CASE
		           WHEN EXCLUDED.hard_limit IS NULL THEN NULL
		           ELSE GREATEST(EXCLUDED.hard_limit, subscription.usage_periods.consumed + subscription.usage_periods.reserved)
		       END,
		       updated_at = EXCLUDED.updated_at
		 WHERE subscription.usage_periods.hard_limit IS DISTINCT FROM EXCLUDED.hard_limit
		RETURNING id`

	periodIDSQL = `
		SELECT id FROM subscription.usage_periods
		WHERE subscriber_type = $1 AND subscriber_id = $2 AND feature_key = $3 AND period_start = $4`

	insertReservationSQL = `
		INSERT INTO subscription.usage_reservations (id, usage_period_id, operation_key, units, state,
		    leased_until, feature_context, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'RESERVED', $5::timestamptz + make_interval(secs => $6::float8), $7, $5, $5)
		ON CONFLICT (operation_key) DO NOTHING
		RETURNING id`

	guardedReserveSQL = `
		UPDATE subscription.usage_periods
		   SET reserved = reserved + $2, counter_version = counter_version + 1, updated_at = $3, version = version + 1
		 WHERE id = $1 AND (hard_limit IS NULL OR consumed + reserved + $2 <= hard_limit)
		RETURNING consumed, reserved, hard_limit`

	reservationStateSQL = `
		SELECT r.operation_key, r.state, r.units, p.feature_key, p.subscriber_type, p.subscriber_id,
		       r.leased_until, p.consumed, p.reserved, p.hard_limit
		FROM subscription.usage_reservations r
		JOIN subscription.usage_periods p ON p.id = r.usage_period_id
		WHERE r.operation_key = $1`
)

func scanReservation(row pgx.Row) (ports.Reservation, error) {
	var r ports.Reservation
	err := row.Scan(&r.OperationKey, &r.State, &r.Units, &r.FeatureKey, &r.SubscriberType, &r.SubscriberID,
		&r.LeasedUntil, &r.Consumed, &r.Reserved, &r.HardLimit)
	return r, err
}

// Reserve implements #14.
func (s *Store) Reserve(ctx context.Context, in ports.ReserveInput) (ports.Reservation, error) {
	var out ports.Reservation
	replay := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var periodID uuid.UUID
		err := tx.QueryRow(ctx, upsertPeriodSQL, in.PeriodID, in.SubscriberType, in.SubscriberID, in.FeatureKey,
			in.PeriodStart, in.PeriodEnd, in.HardLimit, in.Now).Scan(&periodID)
		if errors.Is(err, pgx.ErrNoRows) {
			// Row existed with the same limit: ON CONFLICT … WHERE skipped the update.
			err = tx.QueryRow(ctx, periodIDSQL, in.SubscriberType, in.SubscriberID, in.FeatureKey, in.PeriodStart).Scan(&periodID)
		}
		if err != nil {
			return err
		}
		var rid uuid.UUID
		err = tx.QueryRow(ctx, insertReservationSQL, in.ReservationID, periodID, in.OperationKey, in.Units,
			in.Now, in.Lease.Seconds(), nil).Scan(&rid)
		if errors.Is(err, pgx.ErrNoRows) {
			replay = true
			return nil
		}
		if err != nil {
			return err
		}
		var consumed, reserved int64
		var limit *int64
		err = tx.QueryRow(ctx, guardedReserveSQL, periodID, in.Units, in.Now).Scan(&consumed, &reserved, &limit)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrQuotaExceeded // rolls back the reservation row too
		}
		return err
	})
	if err != nil {
		return ports.Reservation{}, err
	}
	out, err = scanReservation(s.pool.QueryRow(ctx, reservationStateSQL, in.OperationKey))
	if err != nil {
		return ports.Reservation{}, err
	}
	out.Replayed = replay
	return out, nil
}

// Commit implements #15: RESERVED → COMMITTED, reserved -= units,
// consumed += actual, one usage_events row (event_key = operation key).
func (s *Store) Commit(ctx context.Context, operationKey uuid.UUID, unitsActual int64, eventID uuid.UUID, now time.Time) (ports.Reservation, error) {
	replay := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var periodID uuid.UUID
		var units int64
		err := tx.QueryRow(ctx, `
			UPDATE subscription.usage_reservations
			   SET state = 'COMMITTED', committed_at = $2, updated_at = $2, version = version + 1
			 WHERE operation_key = $1 AND state = 'RESERVED'
			RETURNING usage_period_id, units`, operationKey, now).Scan(&periodID, &units)
		if errors.Is(err, pgx.ErrNoRows) {
			return reservationNotReserved(ctx, tx, operationKey, "COMMITTED", &replay)
		}
		if err != nil {
			return err
		}
		if unitsActual < 0 || unitsActual > units {
			return ports.ErrQuotaExceeded // cannot consume more than was reserved
		}
		var subType string
		var subID uuid.UUID
		var feature string
		var periodStart time.Time
		if err := tx.QueryRow(ctx, `
			UPDATE subscription.usage_periods
			   SET reserved = reserved - $2, consumed = consumed + $3, counter_version = counter_version + 1,
			       updated_at = $4, version = version + 1
			 WHERE id = $1
			RETURNING subscriber_type, subscriber_id, feature_key, period_start`,
			periodID, units, unitsActual, now).Scan(&subType, &subID, &feature, &periodStart); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO subscription.usage_events (id, event_key, subscriber_type, subscriber_id, feature_key,
			    units, occurred_at, ingested_at, period_start, origin_service, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $7, $8, 'quota', $7)
			ON CONFLICT (event_key) DO NOTHING`,
			eventID, operationKey, subType, subID, feature, unitsActual, now, periodStart)
		return err
	})
	if err != nil {
		return ports.Reservation{}, err
	}
	r, err := scanReservation(s.pool.QueryRow(ctx, reservationStateSQL, operationKey))
	r.Replayed = replay
	return r, err
}

// Release implements #16: RESERVED → RELEASED, reserved -= units.
func (s *Store) Release(ctx context.Context, operationKey uuid.UUID, now time.Time) (ports.Reservation, error) {
	replay := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var periodID uuid.UUID
		var units int64
		err := tx.QueryRow(ctx, `
			UPDATE subscription.usage_reservations
			   SET state = 'RELEASED', released_at = $2, updated_at = $2, version = version + 1
			 WHERE operation_key = $1 AND state = 'RESERVED'
			RETURNING usage_period_id, units`, operationKey, now).Scan(&periodID, &units)
		if errors.Is(err, pgx.ErrNoRows) {
			return reservationNotReserved(ctx, tx, operationKey, "RELEASED", &replay)
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE subscription.usage_periods
			   SET reserved = reserved - $2, counter_version = counter_version + 1, updated_at = $3, version = version + 1
			 WHERE id = $1`, periodID, units, now)
		return err
	})
	if err != nil {
		return ports.Reservation{}, err
	}
	r, err := scanReservation(s.pool.QueryRow(ctx, reservationStateSQL, operationKey))
	r.Replayed = replay
	return r, err
}

// reservationNotReserved distinguishes "unknown key" (not found), "already in
// the requested final state" (idempotent replay) and "in another final state".
func reservationNotReserved(ctx context.Context, tx pgx.Tx, key uuid.UUID, want string, replay *bool) error {
	var state string
	err := tx.QueryRow(ctx, `SELECT state FROM subscription.usage_reservations WHERE operation_key = $1`, key).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ErrNotFound
	}
	if err != nil {
		return err
	}
	if state == want {
		*replay = true
		return nil
	}
	return ports.ErrReservationState
}

// ExpireReservations returns leases that ran out to the period (reservations
// worker), oldest first on idx_usage_reservations_state_leased_until.
func (s *Store) ExpireReservations(ctx context.Context, now time.Time, limit int) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		WITH x AS (
		    UPDATE subscription.usage_reservations r
		       SET state = 'EXPIRED', updated_at = $1, version = r.version + 1
		     WHERE r.id = ANY (ARRAY(
		            SELECT id FROM subscription.usage_reservations
		            WHERE state = 'RESERVED' AND leased_until < $1
		            ORDER BY leased_until LIMIT $2
		            FOR UPDATE SKIP LOCKED))
		    RETURNING r.usage_period_id, r.units
		), agg AS (
		    SELECT usage_period_id, sum(units) AS units FROM x GROUP BY usage_period_id
		), p AS (
		    UPDATE subscription.usage_periods p
		       SET reserved = p.reserved - agg.units, counter_version = p.counter_version + 1,
		           updated_at = $1, version = p.version + 1
		      FROM agg WHERE p.id = agg.usage_period_id
		    RETURNING 1
		)
		SELECT (SELECT count(*) FROM x)`, now, limit).Scan(&n)
	return n, err
}

// Periods implements #11 for one period start (prefix of the unique index).
func (s *Store) Periods(ctx context.Context, subscriberType string, subscriberID uuid.UUID, periodStart time.Time) ([]ports.UsagePeriod, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT feature_key, period_start, period_end, consumed, reserved, hard_limit
		FROM subscription.usage_periods
		WHERE subscriber_type = $1 AND subscriber_id = $2 AND period_start = $3
		ORDER BY feature_key`, subscriberType, subscriberID, periodStart)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.UsagePeriod
	for rows.Next() {
		var p ports.UsagePeriod
		if err := rows.Scan(&p.FeatureKey, &p.PeriodStart, &p.PeriodEnd, &p.Consumed, &p.Reserved, &p.HardLimit); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
