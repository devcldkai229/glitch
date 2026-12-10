"""The audit retention lives twice: the janitor constant and the trigger
(migration 00007). If the constant drifts below the trigger's interval, every
expire DELETE hits a refused row and aborts, so nothing is ever expired."""

from __future__ import annotations

import re
from pathlib import Path

from lens.adapters.postgres.store import AUDIT_RETENTION_DAYS

MIGRATIONS = Path(__file__).resolve().parents[2] / "migrations"
DOWN_MARKER = "-- +goose Down"


def test_janitor_retention_matches_the_latest_trigger_interval() -> None:
    latest = None
    for f in sorted(MIGRATIONS.glob("*.sql")):
        up = f.read_text(encoding="utf8").split(DOWN_MARKER, 1)[0]
        if re.search(r"CREATE (OR REPLACE )?FUNCTION lens\.audit_events_append_only", up):
            latest = up
    assert latest is not None
    m = re.search(r"OLD\.at < now\(\) - interval '(\d+) days'", latest)
    assert m is not None, "the latest audit trigger has no retention interval"
    assert int(m.group(1)) == AUDIT_RETENTION_DAYS
