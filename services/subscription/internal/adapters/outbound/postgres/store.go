package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/services/subscription/internal/domain/subscription"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store implements ports.SubscriptionStore, EntitlementStore and UsageStore
// with pgx. Every state change runs in one transaction that locks the
// subscription row first and its open invoice second (one lock order for the
// API, the lifecycle worker and payment events), bumps billing_epoch (S3
// fencing), records the transition, rebuilds or clears entitlement snapshots
// and writes the outbox in the same commit.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore constructs a Store.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Pool is the store's pool (the saga store shares it).
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

var _ ports.SubscriptionStore = (*Store)(nil)
var _ ports.EntitlementStore = (*Store)(nil)
var _ ports.UsageStore = (*Store)(nil)

// ---------------------------------------------------------------- catalogue

// Plan rows with their current version (uq_plan_versions_plan_revision, latest
// open revision first). Catalogue tables hold a few dozen rows.
const planCols = `p.id, v.id, p.code, p.name, p.scope, p.tier_rank, p.billing_period, p.price_minor, p.currency, p.trial_days, p.version`

const currentPlanSQL = `
	SELECT ` + planCols + `
	FROM subscription.plans p
	JOIN LATERAL (SELECT pv.id FROM subscription.plan_versions pv
	              WHERE pv.plan_id = p.id AND pv.valid_to IS NULL
	              ORDER BY pv.revision DESC LIMIT 1) v ON true`

// planOfVersionSQL loads the plan of a given (possibly older) version.
const planOfVersionSQL = `
	SELECT ` + planCols + `
	FROM subscription.plan_versions v JOIN subscription.plans p ON p.id = v.plan_id
	WHERE v.id = $1`

const entitlementsSQL = `
	SELECT plan_version_id, feature_key, is_enabled, quota_limit, quota_period
	FROM subscription.plan_entitlements WHERE plan_version_id = ANY($1)
	ORDER BY plan_version_id, feature_key`

func scanPlan(row pgx.Row) (ports.CatalogPlan, error) {
	var p ports.CatalogPlan
	err := row.Scan(&p.ID, &p.VersionID, &p.Code, &p.Name, &p.Scope, &p.TierRank, &p.BillingPeriod,
		&p.PriceMinor, &p.Currency, &p.TrialDays, &p.Version)
	return p, err
}

func attachEntitlements(ctx context.Context, q querier, plans []ports.CatalogPlan) error {
	if len(plans) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(plans))
	byVersion := make(map[uuid.UUID][]int, len(plans))
	for i, p := range plans {
		ids[i] = p.VersionID
		byVersion[p.VersionID] = append(byVersion[p.VersionID], i)
	}
	rows, err := q.Query(ctx, entitlementsSQL, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var vid uuid.UUID
		var e ports.PlanEntitlement
		if err := rows.Scan(&vid, &e.FeatureKey, &e.Enabled, &e.QuotaLimit, &e.QuotaPeriod); err != nil {
			return err
		}
		for _, i := range byVersion[vid] {
			plans[i].Entitlements = append(plans[i].Entitlements, e)
		}
	}
	return rows.Err()
}

// ListPlans implements #1 (ACTIVE plans, optional scope).
func (s *Store) ListPlans(ctx context.Context, scope string) ([]ports.CatalogPlan, error) {
	rows, err := s.pool.Query(ctx, currentPlanSQL+`
		WHERE p.state = 'ACTIVE' AND ($1 = '' OR p.scope = $1)
		ORDER BY p.scope, p.tier_rank, p.code`, scope)
	if err != nil {
		return nil, err
	}
	var out []ports.CatalogPlan
	for rows.Next() {
		p, err := scanPlan(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, attachEntitlements(ctx, s.pool, out)
}

// PlanByCode loads an ACTIVE plan's current version (uq_plans_code).
func (s *Store) PlanByCode(ctx context.Context, code string) (ports.CatalogPlan, error) {
	return planOne(ctx, s.pool, currentPlanSQL+` WHERE p.code = $1 AND p.state = 'ACTIVE'`, code)
}

func planOne(ctx context.Context, q querier, sql string, arg any) (ports.CatalogPlan, error) {
	p, err := scanPlan(q.QueryRow(ctx, sql, arg))
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.CatalogPlan{}, ports.ErrNotFound
	}
	if err != nil {
		return ports.CatalogPlan{}, err
	}
	plans := []ports.CatalogPlan{p}
	if err := attachEntitlements(ctx, q, plans); err != nil {
		return ports.CatalogPlan{}, err
	}
	return plans[0], nil
}

// ------------------------------------------------------------ subscriptions

const subCols = `id, subscriber_type, subscriber_id, plan_version_id, status, grace_until, started_at,
	current_period_start, current_period_end, cancel_at_period_end, canceled_at, trial_end,
	billing_epoch, next_transition_at, scheduled_plan_version_id, created_at, updated_at, version`

func scanSub(row pgx.Row) (subscription.Subscription, error) {
	var x subscription.Subscription
	var st, status string
	err := row.Scan(&x.ID, &st, &x.SubscriberID, &x.PlanVersionID, &status, &x.GraceUntil, &x.StartedAt,
		&x.CurrentPeriodStart, &x.CurrentPeriodEnd, &x.CancelAtPeriodEnd, &x.CanceledAt, &x.TrialEnd,
		&x.BillingEpoch, &x.NextTransitionAt, &x.ScheduledPlanVersionID, &x.CreatedAt, &x.UpdatedAt, &x.Version)
	x.SubscriberType = subscription.SubscriberType(st)
	x.Status = subscription.Status(status)
	return x, err
}

const invoiceCols = `id, subscription_id, subscriber_type, subscriber_id, invoice_number, status, period_start,
	period_end, subtotal_minor, tax_minor, total_minor, currency, issued_at, due_at, paid_at, version`

func scanInvoice(row pgx.Row) (ports.Invoice, error) {
	var i ports.Invoice
	err := row.Scan(&i.ID, &i.SubscriptionID, &i.SubscriberType, &i.SubscriberID, &i.Number, &i.Status,
		&i.PeriodStart, &i.PeriodEnd, &i.SubtotalMinor, &i.TaxMinor, &i.TotalMinor, &i.Currency,
		&i.IssuedAt, &i.DueAt, &i.PaidAt, &i.Version)
	return i, err
}

// loadState completes a subscription with its plans and open invoice.
func loadState(ctx context.Context, q querier, sub subscription.Subscription) (ports.SubState, error) {
	st := ports.SubState{Sub: sub}
	var err error
	if st.Plan, err = planOne(ctx, q, planOfVersionSQL, sub.PlanVersionID); err != nil {
		return ports.SubState{}, fmt.Errorf("plan of subscription: %w", err)
	}
	if sub.ScheduledPlanVersionID != nil {
		p, err := planOne(ctx, q, planOfVersionSQL, *sub.ScheduledPlanVersionID)
		if err != nil {
			return ports.SubState{}, fmt.Errorf("scheduled plan: %w", err)
		}
		st.ScheduledPlan = &p
	}
	// uq_invoices_open_subscription: at most one row.
	inv, err := scanInvoice(q.QueryRow(ctx, `SELECT `+invoiceCols+` FROM subscription.invoices
		WHERE subscription_id = $1 AND status = 'ISSUED'`, sub.ID))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return ports.SubState{}, err
	default:
		st.OpenInvoice = &inv
	}
	return st, nil
}

// CurrentFor loads the subscriber's current subscription via uq_subscriptions_current (nil if none).
func (s *Store) CurrentFor(ctx context.Context, subscriberType string, subscriberID uuid.UUID) (*ports.SubState, error) {
	sub, err := scanSub(s.pool.QueryRow(ctx, `SELECT `+subCols+` FROM subscription.subscriptions
		WHERE subscriber_type = $1 AND subscriber_id = $2 AND status IN ('TRIALING', 'ACTIVE', 'PAST_DUE', 'GRACE')`,
		subscriberType, subscriberID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	st, err := loadState(ctx, s.pool, sub)
	if err != nil {
		return nil, err
	}
	return &st, nil
}

// Get loads one subscription by PK.
func (s *Store) Get(ctx context.Context, id uuid.UUID) (ports.SubState, error) {
	sub, err := scanSub(s.pool.QueryRow(ctx, `SELECT `+subCols+` FROM subscription.subscriptions WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.SubState{}, ports.ErrNotFound
	}
	if err != nil {
		return ports.SubState{}, err
	}
	return loadState(ctx, s.pool, sub)
}

func isUniqueOn(err error, constraints ...string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return false
	}
	for _, c := range constraints {
		if pgErr.ConstraintName == c {
			return true
		}
	}
	return false
}

func isFK(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

// subscriptionByEventID resolves an idempotency key to the subscription it created.
func subscriptionByEventID(ctx context.Context, q querier, eventID uuid.UUID) (subscription.Subscription, error) {
	return scanSub(q.QueryRow(ctx, `SELECT `+prefixed("s.", subCols)+`
		FROM subscription.subscription_transitions t
		JOIN subscription.subscriptions s ON s.id = t.subscription_id
		WHERE t.event_id = $1`, eventID))
}

// Subscribe implements #4: insert + transition + invoice + snapshots + outbox.
func (s *Store) Subscribe(ctx context.Context, in ports.SubscribeInput) (ports.SubState, bool, error) {
	if sub, err := subscriptionByEventID(ctx, s.pool, in.IdempotencyKey); err == nil {
		st, err := loadState(ctx, s.pool, sub)
		return st, false, err
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return ports.SubState{}, false, err
	}
	ch := in.Change
	var out ports.SubState
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Serializes subscribes of one subscriber, so the trial check below
		// cannot race a concurrent subscribe+cancel (released at COMMIT).
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('subscription:' || $1 || ':' || $2::text, 0))`,
			in.SubscriberType, in.SubscriberID); err != nil {
			return err
		}
		if ch.Status == subscription.StatusTrialing {
			var had, current bool
			if err := tx.QueryRow(ctx, `SELECT count(*) > 0, count(*) FILTER (WHERE status IN ('TRIALING','ACTIVE','PAST_DUE','GRACE')) > 0
				FROM subscription.subscriptions WHERE subscriber_type = $1 AND subscriber_id = $2`,
				in.SubscriberType, in.SubscriberID).Scan(&had, &current); err != nil {
				return err
			}
			if current {
				return ports.ErrCurrentExists // resolved below: replay of this key, or another current one
			}
			if had {
				return ports.ErrTrialUsed
			}
		}
		sub, err := scanSub(tx.QueryRow(ctx, `
			INSERT INTO subscription.subscriptions (id, subscriber_type, subscriber_id, plan_version_id, status,
			    started_at, current_period_start, current_period_end, trial_end, billing_epoch,
			    next_transition_at, cancel_at_period_end, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 1, $10, coalesce($11, false), $6, $6)
			RETURNING `+subCols,
			in.SubscriptionID, in.SubscriberType, in.SubscriberID, in.Plan.VersionID, string(ch.Status),
			ch.Now, *ch.PeriodStart, *ch.PeriodEnd, ch.TrialEnd, ch.NextTransitionAt, ch.CancelAtPeriodEnd))
		if err != nil {
			return err
		}
		st := ports.SubState{Sub: sub, Plan: in.Plan}
		if err := sideEffects(ctx, tx, nil, &st, ch); err != nil {
			return err
		}
		out = st
		return nil
	})
	if errors.Is(err, ports.ErrCurrentExists) || isUniqueOn(err, "uq_subscriptions_current", "uq_subscription_transitions_event_id") {
		// Either a concurrent request with the same key won, or the subscriber
		// already has a different current subscription.
		if sub, e2 := subscriptionByEventID(ctx, s.pool, in.IdempotencyKey); e2 == nil {
			st, err := loadState(ctx, s.pool, sub)
			return st, false, err
		}
		return ports.SubState{}, false, ports.ErrCurrentExists
	}
	if err != nil {
		return ports.SubState{}, false, err
	}
	st, err := s.Get(ctx, out.Sub.ID)
	return st, true, err
}

// Mutate implements the shared transition path (#5–#7, lifecycle worker).
func (s *Store) Mutate(ctx context.Context, id uuid.UUID, expectedVersion *int64, decide func(ports.SubState) (ports.SubChange, error)) (ports.SubState, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		sub, err := scanSub(tx.QueryRow(ctx, `SELECT `+subCols+` FROM subscription.subscriptions WHERE id = $1 FOR UPDATE`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		if expectedVersion != nil && *expectedVersion != sub.Version {
			return ports.ErrVersion
		}
		st, err := loadState(ctx, tx, sub)
		if err != nil {
			return err
		}
		ch, err := decide(st)
		if errors.Is(err, subscription.ErrNoChange) {
			return nil
		}
		if err != nil {
			return err
		}
		return applyChange(ctx, tx, st, ch)
	})
	if err != nil {
		return ports.SubState{}, err
	}
	return s.Get(ctx, id)
}

// PaymentEvent implements #12 (F-036: once per event key, stale invoices ignored).
func (s *Store) PaymentEvent(ctx context.Context, invoiceID, eventKey uuid.UUID, outcome string, now time.Time,
	decide func(ports.SubState, ports.Invoice) (ports.SubChange, error)) (ports.Invoice, ports.SubState, bool, error) {
	var subID uuid.UUID
	duplicate := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT subscription_id FROM subscription.invoices WHERE id = $1`, invoiceID).Scan(&subID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrNotFound
			}
			return err
		}
		// Lock order: subscription first, before anything touches the invoice:
		// the event INSERT below takes KEY SHARE on the invoice (FK check), so
		// locking the subscription after it would deadlock two concurrent events.
		sub, err := scanSub(tx.QueryRow(ctx, `SELECT `+subCols+` FROM subscription.subscriptions WHERE id = $1 FOR UPDATE`, subID))
		if err != nil {
			return err
		}
		var recorded uuid.UUID
		err = tx.QueryRow(ctx, `
			INSERT INTO subscription.payment_simulator_events (id, invoice_id, event_key, simulated_status, simulated_at)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (event_key) DO NOTHING RETURNING id`,
			uuid.Must(uuid.NewV7()), invoiceID, eventKey, outcome, now).Scan(&recorded)
		if errors.Is(err, pgx.ErrNoRows) {
			var prevInvoice uuid.UUID
			var prevOutcome string
			if err := tx.QueryRow(ctx, `SELECT invoice_id, simulated_status FROM subscription.payment_simulator_events
				WHERE event_key = $1`, eventKey).Scan(&prevInvoice, &prevOutcome); err != nil {
				return err
			}
			if prevInvoice != invoiceID || prevOutcome != outcome {
				return ports.ErrIdempotencyMismatch
			}
			duplicate = true
			return nil
		}
		if err != nil {
			return err
		}
		inv, err := scanInvoice(tx.QueryRow(ctx, `SELECT `+invoiceCols+` FROM subscription.invoices WHERE id = $1 FOR UPDATE`, invoiceID))
		if err != nil {
			return err
		}
		if inv.Status != "ISSUED" {
			return nil // paid, voided or superseded: the event is recorded and ignored
		}
		st, err := loadState(ctx, tx, sub)
		if err != nil {
			return err
		}
		ch, err := decide(st, inv)
		if errors.Is(err, subscription.ErrNoChange) {
			return nil
		}
		if err != nil {
			return err
		}
		return applyChange(ctx, tx, st, ch)
	})
	if err != nil {
		return ports.Invoice{}, ports.SubState{}, false, err
	}
	inv, err := s.GetInvoice(ctx, invoiceID)
	if err != nil {
		return ports.Invoice{}, ports.SubState{}, false, err
	}
	st, err := s.Get(ctx, subID)
	return inv, st, duplicate, err
}

// applyChange updates the locked subscription then runs the side effects.
func applyChange(ctx context.Context, tx pgx.Tx, before ports.SubState, ch ports.SubChange) error {
	sub, err := scanSub(tx.QueryRow(ctx, `
		UPDATE subscription.subscriptions SET
		    status = $2,
		    plan_version_id = COALESCE($3, plan_version_id),
		    current_period_start = COALESCE($4, current_period_start),
		    current_period_end = COALESCE($5, current_period_end),
		    trial_end = CASE WHEN $6 THEN NULL ELSE COALESCE($7, trial_end) END,
		    grace_until = CASE WHEN $8 THEN NULL ELSE COALESCE($9, grace_until) END,
		    cancel_at_period_end = COALESCE($10, cancel_at_period_end),
		    canceled_at = COALESCE($11, canceled_at),
		    scheduled_plan_version_id = CASE WHEN $12 THEN NULL ELSE COALESCE($13, scheduled_plan_version_id) END,
		    next_transition_at = CASE WHEN $14 THEN NULL ELSE COALESCE($15, next_transition_at) END,
		    billing_epoch = billing_epoch + 1, version = version + 1, updated_at = $16
		WHERE id = $1 AND billing_epoch = $17
		RETURNING `+subCols,
		before.Sub.ID, string(ch.Status), ch.PlanVersionID, ch.PeriodStart, ch.PeriodEnd,
		ch.ClearTrialEnd, ch.TrialEnd, ch.ClearGrace, ch.GraceUntil, ch.CancelAtPeriodEnd, ch.CanceledAt,
		ch.ClearScheduled, ch.ScheduledPlanVersionID, ch.ClearNextTransition, ch.NextTransitionAt,
		ch.Now, before.Sub.BillingEpoch))
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ErrVersion
	}
	if err != nil {
		return err
	}
	after := ports.SubState{Sub: sub, Plan: before.Plan, OpenInvoice: before.OpenInvoice}
	if ch.PlanVersionID != nil && *ch.PlanVersionID != before.Plan.VersionID {
		if after.Plan, err = planOne(ctx, tx, planOfVersionSQL, *ch.PlanVersionID); err != nil {
			return err
		}
	}
	return sideEffects(ctx, tx, &before, &after, ch)
}

// sideEffects writes the transition, invoice changes, snapshots and outbox.
// before == nil for the creating transition.
func sideEffects(ctx context.Context, tx pgx.Tx, before, after *ports.SubState, ch ports.SubChange) error {
	var from *string
	if before != nil {
		f := string(before.Sub.Status)
		from = &f
	}
	eventID := ch.EventID
	if eventID == uuid.Nil {
		eventID = uuid.Must(uuid.NewV7())
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO subscription.subscription_transitions (id, subscription_id, from_status, to_status,
		    effective_at, cause, event_id, actor_user_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $5)`,
		uuid.Must(uuid.NewV7()), after.Sub.ID, from, string(after.Sub.Status), ch.Now, string(ch.Cause), eventID, ch.ActorUserID); err != nil {
		return err
	}
	if open := after.OpenInvoice; open != nil {
		switch {
		case ch.PayOpenInvoice:
			tag, err := tx.Exec(ctx, `UPDATE subscription.invoices SET status = 'PAID', paid_at = $2,
				version = version + 1, updated_at = $2 WHERE id = $1 AND status = 'ISSUED'`, open.ID, ch.Now)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ports.ErrVersion
			}
		case ch.VoidOpenInvoice:
			tag, err := tx.Exec(ctx, `UPDATE subscription.invoices SET status = 'VOID',
				version = version + 1, updated_at = $2 WHERE id = $1 AND status = 'ISSUED'`, open.ID, ch.Now)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ports.ErrVersion
			}
		}
	}
	var issued *ports.Invoice
	if d := ch.IssueInvoice; d != nil {
		inv, err := insertInvoice(ctx, tx, after.Sub, *d, ch.Now)
		if err != nil {
			return err
		}
		issued = &inv
	}
	var policyVersion int64
	switch ch.Snapshot {
	case ports.SnapshotRebuild, ports.SnapshotClear:
		if err := tx.QueryRow(ctx, `SELECT nextval('subscription.policy_version_seq')`).Scan(&policyVersion); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM subscription.entitlement_snapshots
			WHERE subscriber_type = $1 AND subscriber_id = $2`, string(after.Sub.SubscriberType), after.Sub.SubscriberID); err != nil {
			return err
		}
	}
	if ch.Snapshot == ports.SnapshotRebuild && len(after.Plan.Entitlements) > 0 {
		n := len(after.Plan.Entitlements)
		ids, keys, allowed := make([]uuid.UUID, n), make([]string, n), make([]bool, n)
		limits := make([]*int64, n)
		for i, e := range after.Plan.Entitlements {
			ids[i], keys[i], allowed[i], limits[i] = uuid.Must(uuid.NewV7()), e.FeatureKey, e.Enabled, e.QuotaLimit
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO subscription.entitlement_snapshots (id, subscriber_type, subscriber_id, feature_key,
			    allowed, hard_limit, effective_from, expires_at, policy_version, source_subscription_id, created_at, updated_at)
			SELECT u.id, $1, $2, u.key, u.allowed, u.lim, $3, $4, $5, $6, $3, $3
			FROM unnest($7::uuid[], $8::text[], $9::bool[], $10::bigint[]) AS u(id, key, allowed, lim)`,
			string(after.Sub.SubscriberType), after.Sub.SubscriberID, ch.Now, ch.SnapshotExpiresAt,
			policyVersion, after.Sub.ID, ids, keys, allowed, limits); err != nil {
			return err
		}
	}
	// An operator's change leaves its audit row in this transaction.
	if err := opskit.AuditTx(ctx, tx, map[string]any{"subscription_id": after.Sub.ID, "period_end": after.Sub.CurrentPeriodEnd}); err != nil {
		return err
	}
	return writeOutbox(ctx, tx, after, ch, issued, policyVersion)
}

// insertInvoice issues one invoice with its lines (number from invoice_number_seq).
func insertInvoice(ctx context.Context, tx pgx.Tx, sub subscription.Subscription, d ports.InvoiceDraft, now time.Time) (ports.Invoice, error) {
	var subtotal int64
	for _, l := range d.Lines {
		subtotal += l.AmountMinor
	}
	inv, err := scanInvoice(tx.QueryRow(ctx, `
		INSERT INTO subscription.invoices (id, subscriber_type, subscriber_id, subscription_id, invoice_number,
		    status, period_start, period_end, subtotal_minor, tax_minor, total_minor, currency,
		    issued_at, due_at, created_at, updated_at)
		SELECT $1, $2, $3, $4,
		       'INV-' || to_char($8::timestamptz AT TIME ZONE 'UTC', 'YYYYMM') || '-' ||
		           lpad(n.v::text, greatest(7, length(n.v::text)), '0'),
		       'ISSUED', $5, $6, $7, 0, $7, $9, $8, $10, $8, $8
		FROM (SELECT nextval('subscription.invoice_number_seq') AS v) n
		RETURNING `+invoiceCols,
		uuid.Must(uuid.NewV7()), string(sub.SubscriberType), sub.SubscriberID, sub.ID,
		d.PeriodStart, d.PeriodEnd, subtotal, now, d.Currency, now.Add(subscription.InvoiceDue)))
	if err != nil {
		return ports.Invoice{}, err
	}
	for _, l := range d.Lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO subscription.invoice_lines (id, invoice_id, feature_key, description, quantity,
			    unit_price_minor, amount_minor, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5::numeric, $6, $7, $8, $8)`,
			uuid.Must(uuid.NewV7()), inv.ID, l.FeatureKey, l.Description, l.Quantity, l.UnitPriceMinor, l.AmountMinor, now); err != nil {
			return ports.Invoice{}, err
		}
	}
	return inv, nil
}

// writeOutbox emits subscription.changed (always) and entitlement.changed
// (when snapshots changed). Payloads name user_id or community_id so the relay
// routes them to rt:user / rt:comm.
func writeOutbox(ctx context.Context, tx pgx.Tx, st *ports.SubState, ch ports.SubChange, issued *ports.Invoice, policyVersion int64) error {
	base := map[string]any{
		"subscription_id": st.Sub.ID.String(), "subscriber_type": string(st.Sub.SubscriberType),
		"subscriber_id": st.Sub.SubscriberID.String(),
	}
	if st.Sub.SubscriberType == subscription.SubscriberTypeCommunity {
		base["community_id"] = st.Sub.SubscriberID.String()
	} else {
		base["user_id"] = st.Sub.SubscriberID.String()
	}
	changed := map[string]any{
		"status": string(st.Sub.Status), "cause": string(ch.Cause), "plan_code": st.Plan.Code,
		"billing_epoch": st.Sub.BillingEpoch, "cancel_at_period_end": st.Sub.CancelAtPeriodEnd,
		"current_period_end": st.Sub.CurrentPeriodEnd.UTC().Format(time.RFC3339Nano),
	}
	if st.Sub.GraceUntil != nil {
		changed["grace_until"] = st.Sub.GraceUntil.UTC().Format(time.RFC3339Nano)
	}
	if issued != nil {
		changed["invoice_id"] = issued.ID.String()
	}
	events := []struct {
		typ     string
		payload map[string]any
	}{{"subscription.changed", merge(base, changed)}}
	if ch.Snapshot != ports.SnapshotKeep {
		features := map[string]any{}
		if ch.Snapshot == ports.SnapshotRebuild {
			for _, e := range st.Plan.Entitlements {
				features[e.FeatureKey] = map[string]any{"allowed": e.Enabled, "limit": e.QuotaLimit}
			}
		}
		source := "SNAPSHOT"
		if ch.Snapshot == ports.SnapshotClear {
			source = "FREE_DEFAULT"
		}
		events = append(events, struct {
			typ     string
			payload map[string]any
		}{"entitlement.changed", merge(base, map[string]any{
			"policy_version": policyVersion, "source": source, "features": features, "plan_code": st.Plan.Code,
		})})
	}
	for _, e := range events {
		raw, err := json.Marshal(e.payload)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO subscription.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
			    event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
			VALUES ($1, 'subscription', $2, $3, $4, 1, $5, $5, $6, $5, $7)`,
			uuid.Must(uuid.NewV7()), st.Sub.ID, st.Sub.BillingEpoch, e.typ, ch.Now, raw, traceOf(ctx)); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `SELECT pg_notify('subscription_outbox', '')`)
	return err
}

func merge(a, b map[string]any) map[string]any {
	out := make(map[string]any, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

// HasHistory reports whether the subscriber ever had a subscription
// (idx_subscriptions_subscriber_history prefix). One trial per subscriber.
func (s *Store) HasHistory(ctx context.Context, subscriberType string, subscriberID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM subscription.subscriptions
		WHERE subscriber_type = $1 AND subscriber_id = $2)`, subscriberType, subscriberID).Scan(&ok)
	return ok, err
}

// DueSubscriptionIDs walks idx_subscriptions_due (lifecycle worker).
func (s *Store) DueSubscriptionIDs(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id FROM subscription.subscriptions
		WHERE status IN ('TRIALING', 'ACTIVE', 'PAST_DUE', 'GRACE') AND next_transition_at <= $1
		ORDER BY next_transition_at LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ListTransitions implements #8: (subscription_id, effective_at DESC) + id tie-break.
func (s *Store) ListTransitions(ctx context.Context, subscriptionID uuid.UUID, after *ports.TransitionCursor, limit int) ([]ports.Transition, error) {
	var rows pgx.Rows
	var err error
	const cols = `SELECT id, from_status, to_status, cause, effective_at, actor_user_id FROM subscription.subscription_transitions`
	if after == nil {
		rows, err = s.pool.Query(ctx, cols+` WHERE subscription_id = $1
			ORDER BY effective_at DESC, id DESC LIMIT $2`, subscriptionID, limit)
	} else {
		rows, err = s.pool.Query(ctx, cols+` WHERE subscription_id = $1 AND (effective_at, id) < ($2, $3)
			ORDER BY effective_at DESC, id DESC LIMIT $4`, subscriptionID, after.EffectiveAt, after.ID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.Transition
	for rows.Next() {
		var t ports.Transition
		if err := rows.Scan(&t.ID, &t.FromStatus, &t.ToStatus, &t.Cause, &t.EffectiveAt, &t.ActorUserID); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListInvoices implements #9 on idx_invoices_subscriber_issued (subscriber_id, issued_at DESC, id DESC).
func (s *Store) ListInvoices(ctx context.Context, subscriberType string, subscriberID uuid.UUID, after *ports.InvoiceCursor, limit int) ([]ports.Invoice, error) {
	var rows pgx.Rows
	var err error
	q := `SELECT ` + invoiceCols + ` FROM subscription.invoices
		WHERE subscriber_id = $1 AND subscriber_type = $2 AND issued_at IS NOT NULL`
	if after == nil {
		rows, err = s.pool.Query(ctx, q+` ORDER BY issued_at DESC, id DESC LIMIT $3`, subscriberID, subscriberType, limit)
	} else {
		rows, err = s.pool.Query(ctx, q+` AND (issued_at, id) < ($4, $5) ORDER BY issued_at DESC, id DESC LIMIT $3`,
			subscriberID, subscriberType, limit, after.IssuedAt, after.ID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.Invoice
	for rows.Next() {
		inv, err := scanInvoice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// GetInvoice implements #10 (lines by uq_invoice_lines_invoice_source_usage prefix).
func (s *Store) GetInvoice(ctx context.Context, id uuid.UUID) (ports.Invoice, error) {
	inv, err := scanInvoice(s.pool.QueryRow(ctx, `SELECT `+invoiceCols+` FROM subscription.invoices WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.Invoice{}, ports.ErrNotFound
	}
	if err != nil {
		return ports.Invoice{}, err
	}
	rows, err := s.pool.Query(ctx, `SELECT id, feature_key, COALESCE(description, ''), quantity::text,
		unit_price_minor, amount_minor FROM subscription.invoice_lines WHERE invoice_id = $1 ORDER BY created_at, id`, id)
	if err != nil {
		return ports.Invoice{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var l ports.InvoiceLine
		if err := rows.Scan(&l.ID, &l.FeatureKey, &l.Description, &l.Quantity, &l.UnitPriceMinor, &l.AmountMinor); err != nil {
			return ports.Invoice{}, err
		}
		inv.Lines = append(inv.Lines, l)
	}
	return inv, rows.Err()
}

// Snapshots implements #13: one range scan on uq_entitlement_snapshots_subscriber_feature.
func (s *Store) Snapshots(ctx context.Context, subscriberType string, subscriberID uuid.UUID, features []string, now time.Time) ([]ports.Snapshot, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT feature_key, allowed, hard_limit, policy_version, expires_at
		FROM subscription.entitlement_snapshots
		WHERE subscriber_type = $1 AND subscriber_id = $2 AND feature_key = ANY($3)
		  AND (expires_at IS NULL OR expires_at > $4)`, subscriberType, subscriberID, features, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.Snapshot
	for rows.Next() {
		var x ports.Snapshot
		if err := rows.Scan(&x.FeatureKey, &x.Allowed, &x.HardLimit, &x.PolicyVersion, &x.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func prefixed(p, cols string) string {
	out := ""
	field := ""
	flush := func() {
		if field != "" {
			if out != "" {
				out += ", "
			}
			out += p + field
			field = ""
		}
	}
	for _, r := range cols {
		switch r {
		case ',':
			flush()
		case ' ', '\n', '\t':
		default:
			field += string(r)
		}
	}
	flush()
	return out
}
