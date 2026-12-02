package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/devcldkai229/glitch/services/payment/internal/ports"
)

var _ ports.Vault = (*Store)(nil)

const methodCols = `id, holder_type, holder_id, brand, last4, exp_month, exp_year, holder_name,
	fingerprint, charge_behavior, is_default, created_at`

func scanMethod(row pgx.Row) (ports.PaymentMethod, error) {
	var m ports.PaymentMethod
	var em, ey int16
	err := row.Scan(&m.ID, &m.HolderType, &m.HolderID, &m.Brand, &m.Last4, &em, &ey, &m.Holder,
		&m.Fingerprint, &m.ChargeBehavior, &m.IsDefault, &m.CreatedAt)
	m.ExpMonth, m.ExpYear = int(em), int(ey)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ports.ErrNotFound
	}
	return m, err
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// AddMethod saves a card; the first card of a holder becomes the default;
// the same card saved again is returned (uq_payment_methods_fingerprint).
func (s *Store) AddMethod(ctx context.Context, m ports.PaymentMethod) (ports.PaymentMethod, bool, error) {
	var out ports.PaymentMethod
	created := false
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		// Serialise a holder's adds (the default flag and the dedup read).
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1 || ':' || $2::text, 0))`, m.HolderType, m.HolderID); err != nil {
			return err
		}
		var err error
		out, err = scanMethod(tx.QueryRow(ctx, `SELECT `+methodCols+` FROM payment.payment_methods
			WHERE holder_type = $1 AND holder_id = $2 AND fingerprint = $3 AND status = 'ACTIVE'`, m.HolderType, m.HolderID, m.Fingerprint))
		if err == nil || !errors.Is(err, ports.ErrNotFound) {
			return err
		}
		var others int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM payment.payment_methods
			WHERE holder_type = $1 AND holder_id = $2 AND status = 'ACTIVE'`, m.HolderType, m.HolderID).Scan(&others); err != nil {
			return err
		}
		out, err = scanMethod(tx.QueryRow(ctx, `
			INSERT INTO payment.payment_methods (id, holder_type, holder_id, brand, last4, exp_month, exp_year,
			    holder_name, fingerprint, charge_behavior, is_default, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$12)
			RETURNING `+methodCols,
			m.ID, m.HolderType, m.HolderID, m.Brand, m.Last4, m.ExpMonth, m.ExpYear, m.Holder,
			m.Fingerprint, m.ChargeBehavior, others == 0, m.CreatedAt))
		if isUnique(err) {
			return ports.ErrConflict
		}
		created = err == nil
		return err
	})
	return out, created, err
}

// ListMethods uses idx_payment_methods_holder.
func (s *Store) ListMethods(ctx context.Context, holderType string, holderID uuid.UUID) ([]ports.PaymentMethod, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+methodCols+` FROM payment.payment_methods
		WHERE holder_type = $1 AND holder_id = $2 AND status = 'ACTIVE'
		ORDER BY created_at DESC LIMIT 20`, holderType, holderID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ports.PaymentMethod, error) { return scanMethod(r) })
	if out == nil {
		out = []ports.PaymentMethod{}
	}
	return out, err
}

// GetMethod loads an ACTIVE card.
func (s *Store) GetMethod(ctx context.Context, id uuid.UUID) (ports.PaymentMethod, error) {
	return scanMethod(s.Pool.QueryRow(ctx, `SELECT `+methodCols+` FROM payment.payment_methods WHERE id = $1 AND status = 'ACTIVE'`, id))
}

// RemoveMethod removes a card; when it was the default the newest other
// card takes over (auto-renewal keeps working).
func (s *Store) RemoveMethod(ctx context.Context, id uuid.UUID, now time.Time) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var ht string
		var hid uuid.UUID
		var wasDefault bool
		err := tx.QueryRow(ctx, `SELECT holder_type, holder_id, is_default FROM payment.payment_methods
			WHERE id = $1 AND status = 'ACTIVE' FOR UPDATE`, id).Scan(&ht, &hid, &wasDefault)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE payment.payment_methods SET status = 'REMOVED', is_default = false,
			updated_at = $2, version = version + 1 WHERE id = $1`, id, now); err != nil {
			return err
		}
		if !wasDefault {
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE payment.payment_methods SET is_default = true, updated_at = $3, version = version + 1
			WHERE id = (SELECT id FROM payment.payment_methods
			            WHERE holder_type = $1 AND holder_id = $2 AND status = 'ACTIVE'
			            ORDER BY created_at DESC LIMIT 1)`, ht, hid, now)
		return err
	})
}

// SetDefaultMethod makes one card the default (uq_payment_methods_default).
func (s *Store) SetDefaultMethod(ctx context.Context, id uuid.UUID, now time.Time) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var ht string
		var hid uuid.UUID
		err := tx.QueryRow(ctx, `SELECT holder_type, holder_id FROM payment.payment_methods
			WHERE id = $1 AND status = 'ACTIVE' FOR UPDATE`, id).Scan(&ht, &hid)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE payment.payment_methods SET is_default = false, updated_at = $3, version = version + 1
			WHERE holder_type = $1 AND holder_id = $2 AND status = 'ACTIVE' AND is_default`, ht, hid, now); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE payment.payment_methods SET is_default = true, updated_at = $2, version = version + 1 WHERE id = $1`, id, now)
		return err
	})
}

// EraseHolder removes every card of a holder (account erasure).
func (s *Store) EraseHolder(ctx context.Context, holderType string, holderID uuid.UUID, now time.Time) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE payment.payment_methods
		SET status = 'REMOVED', is_default = false, holder_name = '', updated_at = $3, version = version + 1
		WHERE holder_type = $1 AND holder_id = $2 AND status = 'ACTIVE'`, holderType, holderID, now)
	if err != nil {
		return 0, fmt.Errorf("postgres: erase cards: %w", err)
	}
	return tag.RowsAffected(), nil
}
