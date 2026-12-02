package integration_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// TestLedgerInvariants checks the database-level guarantees of the Flares
// ledger (GL-ADR-042): balanced transactions only, immutable entries, no
// negative user balance, idempotency and business uniqueness, one reversal.
func TestLedgerInvariants(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	const source = "01a2f000-0000-7000-8000-000000000001"
	user := uuid.Must(uuid.NewV7())
	acct := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.wallet_accounts (id, owner_type, owner_id, unit_code)
		VALUES ($1, 'USER', $2, 'FLARE_CREDIT')`, acct, user); err != nil {
		t.Fatal(err)
	}
	post := func(key string, businessID uuid.UUID, deltas map[string]int64) (uuid.UUID, error) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		id := uuid.Must(uuid.NewV7())
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.ledger_transactions (id, business_type, business_id, actor_id, idempotency_key, request_hash)
			VALUES ($1, 'DAILY_GRANT', $2, $3, $4, '\x00')`, id, businessID, user, key); err != nil {
			return id, err
		}
		for a, d := range deltas {
			if _, err := tx.Exec(ctx, `INSERT INTO commerce.ledger_entries (id, transaction_id, account_id, unit_code, delta_units)
				VALUES ($1, $2, $3, 'FLARE_CREDIT', $4)`, uuid.Must(uuid.NewV7()), id, a, d); err != nil {
				return id, err
			}
		}
		return id, tx.Commit(ctx)
	}
	expectErr := func(err error, frag string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), frag) {
			t.Fatalf("want error containing %q, got %v", frag, err)
		}
	}

	// Balanced posting commits.
	txID, err := post("grant-key-0001", uuid.Must(uuid.NewV7()), map[string]int64{source: -500, acct.String(): 500})
	if err != nil {
		t.Fatalf("balanced: %v", err)
	}
	// Unbalanced posting is refused at COMMIT by the deferred trigger.
	_, err = post("grant-key-0002", uuid.Must(uuid.NewV7()), map[string]int64{source: -500, acct.String(): 400})
	expectErr(err, "unbalanced")
	// Same actor + idempotency key twice is refused.
	_, err = post("grant-key-0001", uuid.Must(uuid.NewV7()), map[string]int64{source: -1, acct.String(): 1})
	expectErr(err, "uq_ledger_transactions_idempotency")
	// Same business operation twice is refused.
	biz := uuid.Must(uuid.NewV7())
	if _, err := post("grant-key-0003", biz, map[string]int64{source: -1, acct.String(): 1}); err != nil {
		t.Fatal(err)
	}
	_, err = post("grant-key-0004", biz, map[string]int64{source: -1, acct.String(): 1})
	expectErr(err, "uq_ledger_transactions_business")

	// Entries are immutable.
	_, err = pool.Exec(ctx, `UPDATE commerce.ledger_entries SET delta_units = 1 WHERE transaction_id = $1`, txID)
	expectErr(err, "immutable")
	_, err = pool.Exec(ctx, `DELETE FROM commerce.ledger_entries WHERE transaction_id = $1`, txID)
	expectErr(err, "immutable")

	// A user balance cache can never go negative; platform accounts may.
	_, err = pool.Exec(ctx, `UPDATE commerce.wallet_accounts SET balance_cache = -1 WHERE id = $1`, acct)
	expectErr(err, "chk_wallet_accounts_nonneg")
	if _, err := pool.Exec(ctx, `UPDATE commerce.wallet_accounts SET balance_cache = -501 WHERE id = $1`, source); err != nil {
		t.Fatalf("platform negative: %v", err)
	}

	// One reversal per original.
	rev := func(key string) error {
		_, err := pool.Exec(ctx, `INSERT INTO commerce.ledger_transactions (id, business_type, business_id, actor_id, idempotency_key, request_hash, reversal_of)
			VALUES ($1, 'GIFT_REFUND', $2, $3, $4, '\x00', $5)`, uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), user, key, txID)
		return err
	}
	if err := rev("refund-key-01"); err != nil {
		t.Fatal(err)
	}
	expectErr(rev("refund-key-02"), "uq_ledger_transactions_reversal")

	// Gift sends: no self-gift, total = price × quantity.
	gift := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.gift_definitions (id, sku, name, name_vi, price_units, effect_item_id, effect_revision, tier, state)
		VALUES ($1, 'spark', 'Spark', 'Tia lửa', 10, $2, 1, 'SMALL', 'ACTIVE')`, gift, uuid.Must(uuid.NewV7())); err != nil {
		t.Fatal(err)
	}
	send := func(sender, recipient uuid.UUID, qty int, total int64) error {
		_, err := pool.Exec(ctx, `INSERT INTO commerce.gift_sends (id, sender_id, recipient_id, broadcast_id, generation, gift_id,
			price_revision, quantity, unit_price, total_units, ledger_transaction_id, effect_item_id, effect_revision)
			VALUES ($1, $2, $3, $4, 1, $5, 1, $6, 10, $7, $8, $9, 1)`,
			uuid.Must(uuid.NewV7()), sender, recipient, uuid.Must(uuid.NewV7()), gift, qty, total, txID, uuid.Must(uuid.NewV7()))
		return err
	}
	expectErr(send(user, user, 1, 10), "chk_gift_sends_self")
	expectErr(send(user, uuid.Must(uuid.NewV7()), 2, 10), "chk_gift_sends_total")

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM commerce.wallet_accounts WHERE owner_type = 'PLATFORM'`).Scan(&n); err != nil || n != 4 { // grant source, gift sink, top-up source, sales sink (GL-ADR-057)
		t.Fatalf("platform accounts=%d err=%v", n, err)
	}
}
