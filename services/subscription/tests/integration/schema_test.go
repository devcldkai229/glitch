package integration_test

import (
	"database/sql"
	"testing"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/devcldkai229/glitch/services/subscription/migrations"
)

func TestSubscriptionSchemaConstraints(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS subscription`); err != nil {
		t.Fatal(err)
	}
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("subscription.goose_db_version")
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("goose up: %v", err)
	}

	planID := uuid.Must(uuid.NewV7())
	verID := uuid.Must(uuid.NewV7())
	_, err = db.Exec(`
		INSERT INTO subscription.plans (id, code, name, scope, tier_rank, state, billing_period, price_minor, currency, effective_from)
		VALUES ($1,'free','Free','USER',0,'ACTIVE','MONTHLY',0,'USD',now())`, planID)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	_, err = db.Exec(`
		INSERT INTO subscription.plan_versions (id, plan_id, revision, valid_from)
		VALUES ($1,$2,1,now())`, verID, planID)
	if err != nil {
		t.Fatalf("plan_version: %v", err)
	}

	subID := uuid.Must(uuid.NewV7())
	userID := uuid.Must(uuid.NewV7())
	_, err = db.Exec(`
		INSERT INTO subscription.subscriptions (
			id, subscriber_type, subscriber_id, plan_version_id, status,
			started_at, current_period_start, current_period_end, grace_until
		) VALUES ($1,'USER',$2,$3,'GRACE',now(),now(),now()+interval '30 days', now()+interval '3 days')`,
		subID, userID, verID)
	if err != nil {
		t.Fatalf("subscription GRACE: %v", err)
	}

	periodID := uuid.Must(uuid.NewV7())
	_, err = db.Exec(`
		INSERT INTO subscription.usage_periods (
			id, subscriber_type, subscriber_id, feature_key, period_start, period_end,
			consumed, reserved, hard_limit
		) VALUES ($1,'USER',$2,'msg',now(),now()+interval '30 days',5,5,10)`,
		periodID, userID)
	if err != nil {
		t.Fatalf("usage_period: %v", err)
	}
	_, err = db.Exec(`UPDATE subscription.usage_periods SET consumed = 6 WHERE id = $1`, periodID)
	if err == nil {
		t.Fatal("expected hard_limit check violation")
	}

	invID := uuid.Must(uuid.NewV7())
	_, err = db.Exec(`
		INSERT INTO subscription.invoices (
			id, subscriber_type, subscriber_id, subscription_id, invoice_number, status,
			period_start, period_end, subtotal_minor, tax_minor, total_minor, currency
		) VALUES ($1,'USER',$2,$3,'INV-1','DRAFT',now(),now(),100,10,999,'USD')`,
		invID, userID, subID)
	if err == nil {
		t.Fatal("expected invoice total check violation")
	}
}
