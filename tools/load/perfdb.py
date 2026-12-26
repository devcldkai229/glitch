"""Throwaway Postgres for EXPLAIN (ANALYZE, BUFFERS) at realistic volume.

  python tools/load/perfdb.py up        # container glitch-perf-pg (--rm, trust auth, no volume)
  python tools/load/perfdb.py seed      # Broadcast + Commerce schema from the goose files, synthetic rows
  python tools/load/perfdb.py apply MIGRATION  # its Up section (after a change, before/after EXPLAIN)
  python tools/load/perfdb.py sql FILE  # run a SQL file there
  python tools/load/perfdb.py down      # stop it (the --rm container and its data go away)

Never touches glitch-postgres. Synthetic rows only; no real account or token.
"""
from __future__ import annotations

import re
import subprocess
import sys
import time
from pathlib import Path

NAME = "glitch-perf-pg"
REPO = Path(__file__).resolve().parents[2]
MIGRATIONS = [REPO / "services" / "broadcast" / "migrations", REPO / "services" / "commerce" / "migrations"]


def psql(sql: str, check: bool = True) -> str:
    out = subprocess.run(["docker", "exec", "-i", NAME, "psql", "-U", "postgres", "-d", "perf", "-v", "ON_ERROR_STOP=1", "-qtA"],
                         input=sql, capture_output=True, text=True, encoding="utf-8")
    if check and out.returncode != 0:
        raise SystemExit(out.stderr)
    return out.stdout


def up() -> None:
    subprocess.run(["docker", "run", "-d", "--rm", "--name", NAME, "-e", "POSTGRES_HOST_AUTH_METHOD=trust", "-e", "POSTGRES_DB=perf",
                    "--memory", "2g", "--cpus", "4", "postgres:17-alpine@sha256:266d3c257594e195b309ae9d1805e54c788f1d7b375f56bf6c367aac6c917e7b", "-c", "shared_buffers=512MB", "-c", "work_mem=16MB",
                    "-c", "max_wal_size=4GB", "-c", "synchronous_commit=off"], check=True)
    for _ in range(60):
        if subprocess.run(["docker", "exec", NAME, "pg_isready", "-U", "postgres"], capture_output=True).returncode == 0:
            break
        time.sleep(1)
    time.sleep(2)
    print("up")


def goose_up(path: Path) -> str:
    text = path.read_text(encoding="utf-8")
    body = text.split("-- +goose Down")[0].split("-- +goose Up", 1)[1]
    return re.sub(r"^-- \+goose Statement(Begin|End)\s*$", "", body, flags=re.M)


SEED = """
SET synchronous_commit = off;
-- 200k broadcasts by 20k hosts over a year; ~60 live now (a few hot), the rest ended.
INSERT INTO broadcast.broadcasts (id, host_user_id, origin_type, title, audience, discoverable, orientation, state, generation,
    stream_key, created_at, updated_at, live_at, ended_at, version, synthetic)
SELECT md5('b'||g)::uuid, md5('h'||(g % 20000))::uuid, 'PERSONAL', 'synthetic '||g, 'PUBLIC', (g % 3 <> 0), 'PORTRAIT',
       CASE WHEN g <= 60 THEN 'LIVE' ELSE 'ENDED' END, 1, md5('k'||g)||md5('kk'||g),
       now() - (g % 365) * interval '1 day', now() - (g % 365) * interval '1 day',
       now() - (g % 365) * interval '1 day', CASE WHEN g <= 60 THEN NULL ELSE now() - (g % 365) * interval '1 day' + interval '1 hour' END, 1, true
FROM generate_series(1, 200000) g
ON CONFLICT DO NOTHING;
-- 600k moderation actions: chat bans/unbans/timeouts and watch bans, concentrated on hot broadcasts.
INSERT INTO broadcast.broadcast_moderation_actions (id, broadcast_id, actor_user_id, target_user_id, action, expires_at, created_at)
SELECT md5('m'||g)::uuid, md5('b'||(1 + (g % 50) * (g % 7 + 1)))::uuid, md5('h1')::uuid, md5('u'||(g % 50000))::uuid,
       (ARRAY['BAN_CHAT','UNBAN_CHAT','TIMEOUT_CHAT','BAN_WATCH','UNBAN_WATCH','SLOW_MODE'])[1 + g % 6],
       CASE WHEN g % 6 = 2 THEN now() + interval '10 minutes' END, now() - (g % 86400) * interval '1 second'
FROM generate_series(1, 600000) g;
-- Wallets for 100k users; 1M gift sends with balanced ledger transactions (2 entries each).
INSERT INTO commerce.wallet_accounts (id, owner_type, owner_id, unit_code, purpose, balance_cache)
SELECT md5('w'||g)::uuid, 'USER', md5('u'||g)::uuid, 'FLARE_CREDIT', 'SPENDABLE', 1000 FROM generate_series(1, 100000) g
ON CONFLICT DO NOTHING;
"""

SEED_GIFTS = """
SET synchronous_commit = off;
BEGIN; -- the balance check is deferred to commit: both legs of every transaction go in together
INSERT INTO commerce.gift_definitions (id, sku, name, name_vi, price_units, tier, sort_order, state, effect_item_id, effect_revision)
VALUES ('00000000-0000-0000-0000-0000000000aa', 'synthetic-rose', 'Rose', 'Hoa hồng', 1, 'SMALL', 1, 'ACTIVE',
        '00000000-0000-0000-0000-0000000000bb', 1) ON CONFLICT DO NOTHING;
INSERT INTO commerce.ledger_transactions (id, business_type, business_id, actor_id, idempotency_key, request_hash, state, created_at)
SELECT md5('t'||g)::uuid, 'GIFT_SEND', md5('s'||g)::uuid, md5('u'||(g % 100000))::uuid, 'synthetic-'||g, '\\x00', 'COMMITTED',
       now() - (g % 2592000) * interval '1 second'
FROM generate_series(1, 1000000) g;
INSERT INTO commerce.ledger_entries (id, transaction_id, account_id, unit_code, delta_units, created_at)
SELECT md5('e1'||g)::uuid, md5('t'||g)::uuid, md5('w'||(1 + g % 100000))::uuid, 'FLARE_CREDIT', -1, now() - (g % 2592000) * interval '1 second'
FROM generate_series(1, 1000000) g;
INSERT INTO commerce.ledger_entries (id, transaction_id, account_id, unit_code, delta_units, created_at)
SELECT md5('e2'||g)::uuid, md5('t'||g)::uuid, '01a2f000-0000-7000-8000-000000000002', 'FLARE_CREDIT', 1, now() - (g % 2592000) * interval '1 second'
FROM generate_series(1, 1000000) g;
INSERT INTO commerce.gift_sends (id, sender_id, recipient_id, broadcast_id, generation, gift_id, price_revision, quantity, unit_price, total_units,
    ledger_transaction_id, state, created_at, updated_at, effect_item_id, effect_revision)
SELECT md5('s'||g)::uuid, md5('u'||(g % 100000))::uuid, md5('h'||(g % 20000))::uuid, md5('b'||(1 + g % 60))::uuid, 1,
       '00000000-0000-0000-0000-0000000000aa', 1, 1, 1, 1, md5('t'||g)::uuid, 'COMMITTED',
       now() - (g % 2592000) * interval '1 second', now() - (g % 2592000) * interval '1 second',
       '00000000-0000-0000-0000-0000000000bb', 1
FROM generate_series(1, 1000000) g;
COMMIT;
ANALYZE;
"""


def seed() -> None:
    psql("CREATE SCHEMA IF NOT EXISTS broadcast; CREATE SCHEMA IF NOT EXISTS commerce;")
    for d in MIGRATIONS:
        for f in sorted(d.glob("*.sql")):
            psql(goose_up(f))
            print("migrated", f.name)
    psql(SEED)
    print("seeded broadcast + wallets")
    psql(SEED_GIFTS)
    print("seeded gifts + ledger")
    print(psql("""SELECT 'broadcasts', count(*) FROM broadcast.broadcasts UNION ALL SELECT 'moderation', count(*) FROM broadcast.broadcast_moderation_actions
                  UNION ALL SELECT 'gift_sends', count(*) FROM commerce.gift_sends UNION ALL SELECT 'ledger_entries', count(*) FROM commerce.ledger_entries"""))


def main() -> None:
    cmd = sys.argv[1]
    if cmd == "up":
        up()
    elif cmd == "seed":
        seed()
    elif cmd == "apply":  # the Up section of one migration file, then ANALYZE
        psql(goose_up(Path(sys.argv[2])) + "; ANALYZE;")
        print("applied", Path(sys.argv[2]).name)
    elif cmd == "sql":
        print(psql(Path(sys.argv[2]).read_text(encoding="utf-8"), check=False))
    elif cmd == "down":
        subprocess.run(["docker", "stop", NAME], check=False)


if __name__ == "__main__":
    main()
