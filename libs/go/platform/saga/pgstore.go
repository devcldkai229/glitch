package saga

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Schema is the DDL a service adds in a goose migration (replace %[1]s with
// its schema name). Instances are mutable (version); steps are an
// append-only log of every attempt for audit and debugging.
const Schema = `
CREATE TABLE %[1]s.saga_instances (
    id          uuid PRIMARY KEY,
    saga        text NOT NULL,
    state       text NOT NULL,
    step        smallint NOT NULL DEFAULT 0,
    data        jsonb NOT NULL,
    attempts    integer NOT NULL DEFAULT 0,
    next_at     timestamptz NOT NULL,
    deadline    timestamptz,
    last_error  text,
    lease_owner text,
    lease_until timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    version     bigint NOT NULL DEFAULT 1,
    CONSTRAINT chk_saga_instances_state CHECK (state IN ('RUNNING', 'WAITING', 'COMPENSATING', 'COMPLETED', 'COMPENSATED', 'FAILED'))
);
-- Query: Claim — due, unfinished instances (WHERE state IN (…) AND next_at <= now ORDER BY next_at).
CREATE INDEX idx_saga_instances_due ON %[1]s.saga_instances (next_at) WHERE state IN ('RUNNING', 'WAITING', 'COMPENSATING');
CREATE TABLE %[1]s.saga_steps (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    saga_id    uuid NOT NULL REFERENCES %[1]s.saga_instances (id),
    step       text NOT NULL,
    phase      text NOT NULL,
    outcome    text NOT NULL,
    error      text,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_saga_steps_phase CHECK (phase IN ('DO', 'COMPENSATE')),
    CONSTRAINT chk_saga_steps_outcome CHECK (outcome IN ('OK', 'WAIT', 'RETRY', 'STUCK', 'FAILED'))
);
-- Query: an instance's history (WHERE saga_id = $1 ORDER BY id).
CREATE INDEX idx_saga_steps_saga ON %[1]s.saga_steps (saga_id, id);
`

var schemaName = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// PGStore is the Postgres Store of one service schema.
type PGStore struct {
	pool   *pgxpool.Pool
	schema string
}

// NewPGStore uses <schema>.saga_instances / saga_steps.
func NewPGStore(pool *pgxpool.Pool, schema string) (*PGStore, error) {
	if !schemaName.MatchString(schema) {
		return nil, fmt.Errorf("saga: bad schema %q", schema)
	}
	return &PGStore{pool: pool, schema: schema}, nil
}

func (s *PGStore) t(name string) string { return s.schema + "." + name }

const cols = `id, saga, state, step, data, attempts, next_at, deadline, COALESCE(last_error, ''), version`

func scan(row pgx.Row) (Instance, error) {
	var in Instance
	err := row.Scan(&in.ID, &in.Saga, &in.State, &in.Step, &in.Data, &in.Attempts, &in.NextAt, &in.Deadline, &in.LastError, &in.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return in, ErrNotFound
	}
	return in, err
}

// Create inserts a new instance (an existing id is a replay: no error).
func (s *PGStore) Create(ctx context.Context, in Instance, now time.Time) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO `+s.t("saga_instances")+` (id, saga, state, step, data, next_at, created_at, updated_at)
		VALUES ($1, $2, $3, 0, $4, $5, $5, $5) ON CONFLICT (id) DO NOTHING`, in.ID, in.Saga, in.State, in.Data, now)
	return err
}

// Get reads an instance.
func (s *PGStore) Get(ctx context.Context, id uuid.UUID) (Instance, error) {
	return scan(s.pool.QueryRow(ctx, `SELECT `+cols+` FROM `+s.t("saga_instances")+` WHERE id = $1`, id))
}

// Claim leases due, unfinished instances (one when id is set): FOR UPDATE
// SKIP LOCKED, so replicas never take the same instance; an expired lease
// (crashed worker) is taken over.
func (s *PGStore) Claim(ctx context.Context, id *uuid.UUID, owner string, lease time.Duration, limit int, now time.Time) ([]Instance, error) {
	rows, err := s.pool.Query(ctx, `UPDATE `+s.t("saga_instances")+` i SET lease_owner = $1, lease_until = $2
		WHERE i.id IN (SELECT id FROM `+s.t("saga_instances")+`
			WHERE state IN ('RUNNING', 'WAITING', 'COMPENSATING') AND next_at <= $3
			  AND (lease_until IS NULL OR lease_until < $3) AND ($4::uuid IS NULL OR id = $4)
			ORDER BY next_at LIMIT $5 FOR UPDATE SKIP LOCKED)
		RETURNING `+cols, owner, now.Add(lease), now, id, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Instance, error) { return scan(r) })
}

// Save writes the instance back while the lease is ours; release drops the
// lease (parked or ended) so a Signal or another worker can take it next.
func (s *PGStore) Save(ctx context.Context, in Instance, owner string, release bool, now time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE `+s.t("saga_instances")+` SET state = $3, step = $4, data = $5, attempts = $6,
			next_at = $7, deadline = $8, last_error = NULLIF($9, ''), updated_at = $10, version = version + 1,
			lease_owner = CASE WHEN $11 THEN NULL ELSE lease_owner END,
			lease_until = CASE WHEN $11 THEN NULL ELSE lease_until END
		WHERE id = $1 AND lease_owner = $2`, in.ID, owner, in.State, in.Step, in.Data, in.Attempts, in.NextAt, in.Deadline, in.LastError, now, release)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrLeaseLost
	}
	return nil
}

// Log appends one attempt to the instance history.
func (s *PGStore) Log(ctx context.Context, id uuid.UUID, step, phase, outcome, errText string, now time.Time) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO `+s.t("saga_steps")+` (saga_id, step, phase, outcome, error, created_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6)`, id, step, phase, outcome, errText, now)
	return err
}

// Resume applies update to a WAITING (or due RUNNING) instance's data and
// makes it due now; false when it is not waiting (already moved on).
func (s *PGStore) Resume(ctx context.Context, id uuid.UUID, update func(json.RawMessage) (json.RawMessage, error), now time.Time) (bool, error) {
	resumed := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var data json.RawMessage
		var state string
		err := tx.QueryRow(ctx, `SELECT data, state FROM `+s.t("saga_instances")+` WHERE id = $1 FOR UPDATE`, id).Scan(&data, &state)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil || (state != Waiting && state != Running) {
			return err
		}
		if update != nil {
			if data, err = update(data); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE `+s.t("saga_instances")+` SET data = $2, state = 'RUNNING', next_at = $3, updated_at = $3,
			version = version + 1 WHERE id = $1`, id, data, now)
		resumed = err == nil
		return err
	})
	return resumed, err
}
