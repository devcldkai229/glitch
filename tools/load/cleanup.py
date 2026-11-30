"""Delete every load-test broadcast (title starts with LOADTEST) and the rows
it left in Broadcast and Notification. Flares gift sends stay: the ledger is
append-only by design (see the SQL below).
Local glitch-postgres only. Usage: python tools/load/cleanup.py ["E2E live "]  (default prefix LOADTEST)
"""
from __future__ import annotations

import os
import sys

sys.path.insert(0, os.path.dirname(__file__))
from common import TITLE_PREFIX, psql  # noqa: E402

SQL = """
BEGIN;
CREATE TEMP TABLE lt AS SELECT id FROM broadcast.broadcasts WHERE title LIKE '{prefix}%';
-- Commerce keeps the test gifts: the Flares ledger is append-only (a trigger
-- refuses deletes; corrections are compensating transactions). Simulated
-- credits only; the sends keep the test broadcast id.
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


def main(prefix: str = TITLE_PREFIX) -> None:
    # Titles come from our own tools: letters, digits and spaces only.
    if not prefix or not all(c.isalnum() or c in " -_" for c in prefix):
        raise SystemExit("cleanup: bad prefix")
    out = psql(SQL.replace("{prefix}", prefix))
    if out.returncode != 0:
        print(out.stderr)
        raise SystemExit(1)
    print(out.stdout.strip())


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else TITLE_PREFIX)
