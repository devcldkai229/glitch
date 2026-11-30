"""Delete every load-test broadcast (title starts with LOADTEST) and the rows
it left in Broadcast, Commerce (gift sends and their ledger transactions, with
wallet balances recomputed from the remaining ledger) and Notification.
Local glitch-postgres only. Usage: python tools/load/cleanup.py
"""
from __future__ import annotations

import os
import sys

sys.path.insert(0, os.path.dirname(__file__))
from common import TITLE_PREFIX, psql  # noqa: E402

SQL = f"""
BEGIN;
CREATE TEMP TABLE lt AS SELECT id FROM broadcast.broadcasts WHERE title LIKE '{TITLE_PREFIX}%';
-- Commerce: the test gifts and their (balanced) ledger transactions.
CREATE TEMP TABLE ltx AS
  SELECT ledger_transaction_id AS id FROM commerce.gift_sends WHERE broadcast_id IN (SELECT id FROM lt)
  UNION SELECT refund_transaction_id FROM commerce.gift_sends WHERE broadcast_id IN (SELECT id FROM lt) AND refund_transaction_id IS NOT NULL;
CREATE TEMP TABLE lacct AS SELECT DISTINCT account_id AS id FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM ltx);
DELETE FROM commerce.outbox_events WHERE aggregate_id IN (SELECT id FROM commerce.gift_sends WHERE broadcast_id IN (SELECT id FROM lt));
DELETE FROM commerce.gift_sends WHERE broadcast_id IN (SELECT id FROM lt);
DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM ltx);
DELETE FROM commerce.ledger_transactions WHERE id IN (SELECT id FROM ltx);
DELETE FROM commerce.broadcast_gift_policies WHERE broadcast_id IN (SELECT id FROM lt);
UPDATE commerce.wallet_accounts w SET balance_cache = coalesce((SELECT sum(delta_units) FROM commerce.ledger_entries e WHERE e.account_id = w.id), 0)
  WHERE w.id IN (SELECT id FROM lacct) AND w.owner_type = 'USER'; -- platform accounts keep no cache by design
-- Notification: "went live" rows pointing at the test broadcasts.
DELETE FROM notification.notification_deliveries WHERE notification_id IN
  (SELECT id FROM notification.notifications WHERE object_id IN (SELECT id FROM lt));
DELETE FROM notification.notifications WHERE object_id IN (SELECT id FROM lt);
-- Broadcast.
DELETE FROM broadcast.outbox_events WHERE aggregate_id IN (SELECT id FROM lt);
DELETE FROM broadcast.broadcast_moderation_actions WHERE broadcast_id IN (SELECT id FROM lt);
DELETE FROM broadcast.broadcast_shares WHERE broadcast_id IN (SELECT id FROM lt);
DELETE FROM broadcast.broadcast_roles WHERE broadcast_id IN (SELECT id FROM lt);
DELETE FROM broadcast.broadcast_recording_consents WHERE broadcast_id IN (SELECT id FROM lt);
DELETE FROM broadcast.broadcast_outputs WHERE broadcast_id IN (SELECT id FROM lt);
DELETE FROM broadcast.broadcasts WHERE id IN (SELECT id FROM lt);
SELECT 'deleted broadcasts', count(*) FROM lt;
COMMIT;
"""


def main() -> None:
    out = psql(SQL)
    if out.returncode != 0:
        print(out.stderr)
        raise SystemExit(1)
    print(out.stdout.strip())


if __name__ == "__main__":
    main()
