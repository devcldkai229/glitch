"""Load materialized shards into a LOCAL Postgres container with COPY; unload by manifest ids.

The only transport is `docker exec -i <container> psql` over the container's
local socket, so no password is read, stored or printed, and nothing can reach
a remote host. Only allowlisted local containers are accepted, and the caller
must pass --confirm. Each table is one COPY statement (atomic); constraints are
never disabled, so a bad row fails that table and nothing of it is written.
"""

from __future__ import annotations

import json
import re
import subprocess
from collections.abc import Callable, Iterator
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from .core import SEED_ISSUER
from .shards import read_rows

SCHEMAS = ["identity", "subscription", "community", "messaging", "notification"]
ROWS_PER_TX = 250_000  # a crash loses at most one slice, and temp space stays small
ALLOWED_CONTAINERS = {"glitch-postgres", "worldseed-verify-pg"}


@dataclass(frozen=True)
class Target:
    container: str
    user: str
    db: str

    def __post_init__(self) -> None:
        if self.container not in ALLOWED_CONTAINERS:
            raise SystemExit(f"refusing container {self.container!r}; allowed: {sorted(ALLOWED_CONTAINERS)}")

    def _cmd(self, *extra: str) -> list[str]:
        return [
            "docker",
            "exec",
            "-i",
            self.container,
            "psql",
            "-X",
            "-q",
            "-v",
            "ON_ERROR_STOP=1",
            "-U",
            self.user,
            "-d",
            self.db,
            *extra,
        ]

    def query(self, sql: str) -> list[list[str]]:
        # SQL goes on stdin: a preflight over 50k handles is far longer than
        # the Windows command-line limit (32k chars, WinError 206).
        res = subprocess.run(
            self._cmd("-At", "-F", "\t", "-f", "-"),
            input=sql,
            capture_output=True,
            text=True,
            encoding="utf8",
            check=False,
        )
        if res.returncode != 0:
            raise RuntimeError(res.stderr.strip())
        return [line.split("\t") for line in res.stdout.splitlines() if line]

    def script(self, chunks: Iterator[bytes]) -> str:
        """Run a psql script streamed on stdin (COPY data inline); returns stdout."""
        p = subprocess.Popen(
            self._cmd("-f", "-"), stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE
        )
        if p.stdin is None:  # Popen with stdin=PIPE always sets it
            raise RuntimeError("psql stdin is not available")
        try:
            for c in chunks:
                p.stdin.write(c)
            p.stdin.close()
        except BrokenPipeError:
            pass
        out, err = p.communicate()
        if p.returncode != 0:
            raise RuntimeError(err.decode("utf8", "replace").strip()[:2000])
        return out.decode("utf8", "replace")


def _esc(s: str) -> str:
    return s.replace("\\", "\\\\").replace("\t", "\\t").replace("\n", "\\n").replace("\r", "\\r")


def _cell(v: Any, udt: str) -> str:
    if v is None:
        return "\\N"
    if isinstance(v, bool):
        return "t" if v else "f"
    if udt == "bytea":
        return _esc("\\x" + v)
    if isinstance(v, (dict, list)):
        return _esc(json.dumps(v, ensure_ascii=False))
    return _esc(str(v))


def _columns(t: Target, schema: str) -> dict[str, dict[str, str]]:
    out: dict[str, dict[str, str]] = {}
    for table, col, udt in t.query(
        f"select table_name, column_name, udt_name from information_schema.columns where table_schema='{schema}' "
        "order by table_name, ordinal_position"
    ):
        out.setdefault(table, {})[col] = udt
    return out


def _fk_order(t: Target, schema: str, tables: list[str]) -> list[str]:
    deps: dict[str, set[str]] = {x: set() for x in tables}
    for child, parent in t.query(
        "select conrelid::regclass::text, confrelid::regclass::text from pg_constraint "
        f"where contype='f' and connamespace='{schema}'::regnamespace"
    ):
        ch, pa = child.split(".")[-1], parent.split(".")[-1]
        if ch in deps and pa in deps and ch != pa:
            deps[ch].add(pa)
    order: list[str] = []
    while deps:
        ready = sorted(x for x, d in deps.items() if not d)
        if not ready:
            raise RuntimeError(f"FK cycle in {schema}: {sorted(deps)}")
        order += ready
        for x in ready:
            del deps[x]
        for d in deps.values():
            d.difference_update(ready)
    return order


def _manifest(out: Path) -> dict[str, Any]:
    data: dict[str, Any] = json.loads((out / "operational" / "manifest.json").read_text(encoding="utf8"))
    return data


def _tables(man: dict[str, Any], schema: str) -> list[str]:
    return sorted(k.split(".", 1)[1] for k, v in man["tables"].items() if k.startswith(schema + ".") and v["rows"])


def _uuid_array(ids: list[str]) -> str:
    return "'{" + ",".join(ids) + "}'::uuid[]"


def preflight(t: Target, out: Path) -> dict[str, Any]:
    """Refuse loading next to ANOTHER seed and any collision with real rows.

    Rows of this very manifest that are still present (kept by `unload` because
    live data references them) are not a clash: their ids are deterministic and
    `load` skips them on conflict."""
    op = out / "operational"
    users = list(read_rows(op / "identity", "user_profiles"))
    comms = list(read_rows(op / "community", "communities"))
    user_ids, comm_ids = _uuid_array([r["id"] for r in users]), _uuid_array([r["id"] for r in comms])
    other_seed = int(
        t.query(
            f"select count(*) from identity.user_profiles where oidc_issuer='{SEED_ISSUER}' and id <> ALL({user_ids})"
        )[0][0]
    )

    def clash(table: str, col: str, vals: list[str], own_ids: str) -> int:
        lit = ",".join("'" + v.replace("'", "''") + "'" for v in vals)
        return int(
            t.query(
                f"select count(*) from {table} where {col} in ({lit}) and deleted_at is null and id <> ALL({own_ids})"
            )[0][0]
        )

    return {
        "seed_users_already_present": other_seed,
        "handle_clash_with_real_users": clash(
            "identity.user_profiles", "handle_normalized", [r["handle_normalized"] for r in users], user_ids
        ),
        "slug_clash_with_real_communities": clash(
            "community.communities", "slug_normalized", [r["slug_normalized"] for r in comms], comm_ids
        ),
    }


def _primary_keys(t: Target, schema: str) -> dict[str, list[str]]:
    pks: dict[str, list[str]] = {}
    for table, col in t.query(
        "select tc.table_name, kcu.column_name from information_schema.table_constraints tc "
        "join information_schema.key_column_usage kcu using (constraint_schema, constraint_name) "
        f"where tc.table_schema='{schema}' and tc.constraint_type='PRIMARY KEY' order by kcu.ordinal_position"
    ):
        pks.setdefault(table, []).append(col)
    return pks


def _referencing(t: Target, schema: str, table: str) -> list[tuple[str, str]]:
    """(child table, child column) of single-column FKs that point at schema.table."""
    rows = t.query(
        "select c.conrelid::regclass::text, a.attname from pg_constraint c "
        "join pg_attribute a on a.attrelid = c.conrelid and a.attnum = c.conkey[1] "
        f"where c.contype = 'f' and array_length(c.conkey, 1) = 1 and c.confrelid = '{schema}.{table}'::regclass"
    )
    return [(child, col) for child, col in rows]


def load(t: Target, out: Path, log: Callable[[str], None]) -> dict[str, int]:
    op = out / "operational"
    man = _manifest(out)
    counts: dict[str, int] = {}
    for schema in SCHEMAS:
        tables = _tables(man, schema)
        if not tables:
            continue
        meta = _columns(t, schema)
        for table in _fk_order(t, schema, tables):
            if table not in meta:
                raise RuntimeError(f"{schema}.{table} does not exist; run the service migrations first")
            keys: set[str] = set()
            for r in read_rows(op / schema, table):
                keys.update(r)  # every row: some tables have optional keys (SYSTEM notices)
            unknown = keys - set(meta[table])
            if unknown:
                raise RuntimeError(f"{schema}.{table}: columns not in the live schema: {sorted(unknown)}")
            cols = [c for c in meta[table] if c in keys]
            udts = [meta[table][c] for c in cols]
            n = 0

            def body(
                cols: list[str] = cols, udts: list[str] = udts, schema: str = schema, table: str = table
            ) -> Iterator[bytes]:
                nonlocal n
                collist = ",".join(f'"{c}"' for c in cols)
                # Staging + ON CONFLICT DO NOTHING. On an empty database every row goes in. On a
                # database the services have already worked on (a reload), live rows win: a row
                # `unload` kept comes back with the same id, and a newer live row holding the same
                # natural key (an entitlement snapshot after a renewal) is not overwritten by the
                # older seed row. Skips are counted and reported; the preflight still refuses
                # clashes with real users and communities.
                begin = (
                    "SET synchronous_commit = off;\nBEGIN;\n"
                    f'CREATE TEMP TABLE ws_stage (LIKE "{schema}"."{table}" INCLUDING DEFAULTS) ON COMMIT DROP;\n'
                    f"COPY ws_stage ({collist}) FROM STDIN;\n"
                ).encode()
                end = (
                    f'\\.\n\\pset tuples_only on\nWITH ins AS (INSERT INTO "{schema}"."{table}" ({collist}) '
                    f"SELECT {collist} FROM ws_stage ON CONFLICT DO NOTHING RETURNING 1) "
                    "SELECT 'inserted', count(*) FROM ins;\nCOMMIT;\n"
                ).encode()
                yield begin
                buf: list[str] = []
                for r in read_rows(op / schema, table):
                    buf.append("\t".join(_cell(r.get(c), u) for c, u in zip(cols, udts, strict=True)))
                    n += 1
                    if len(buf) >= 5000:
                        yield ("\n".join(buf) + "\n").encode()
                        buf = []
                        if n % ROWS_PER_TX == 0:
                            yield end
                            yield begin
                if buf:
                    yield ("\n".join(buf) + "\n").encode()
                yield end

            res = t.script(body())
            inserted = sum(int(x.split("|")[-1]) for x in res.splitlines() if "inserted" in x)
            counts[f"{schema}.{table}"] = inserted
            skipped = n - inserted
            log(f"loaded {schema}.{table}: {inserted}" + (f" (skipped {skipped} already present)" if skipped else ""))
    return counts


def sync_topics(t: Target, out: Path) -> dict[str, int]:
    """Merge settings.topic_keys into already-loaded seed communities, in place.

    Keeps everything else (rules, ai, memberships people created by joining) and
    bumps version so preview ETags and read-through caches refresh.
    """
    op = out / "operational"
    vals = []
    for r in read_rows(op / "community", "communities"):
        topics = json.loads(r["settings"]).get("topic_keys") or []
        vals.append(f"('{r['id']}'::uuid, '{json.dumps(topics)}'::jsonb)")
    if not vals:
        return {"updated": 0}
    t.script(
        iter(
            [
                (
                    "BEGIN;\nCREATE TEMP TABLE ws_topics (id uuid PRIMARY KEY, topics jsonb);\n"
                    f"INSERT INTO ws_topics VALUES {','.join(vals)};\n"
                    "UPDATE community.communities c SET settings = coalesce(c.settings, '{}'::jsonb) "
                    "|| jsonb_build_object('topic_keys', w.topics), version = c.version + 1, updated_at = now() "
                    "FROM ws_topics w WHERE c.id = w.id;\nCOMMIT;\n"
                ).encode()
            ]
        )
    )
    n = t.query("select count(*) from community.communities where settings ? 'topic_keys'")[0][0]
    return {"communities_with_topics": int(n), "seed_rows": len(vals)}


def sync_languages(t: Target, out: Path) -> dict[str, int]:
    """Set communities.primary_language from the world plan (GL-ADR-033).

    The world gives each community a language (vi, en, bilingual, ja, ko, zh,
    th, es); the loader dropped it before the column existed. bilingual maps
    to "mul". Only rows still NULL are set, so an admin's choice is kept.
    """
    from .shards import read_rows as read_world

    mapping = {"bilingual": "mul"}
    vals = []
    for c in read_world(out / "world", "communities"):
        lang = c.get("lang")
        if not lang:
            continue
        code = mapping.get(lang, lang)
        if not re.fullmatch(r"[a-z]{2,3}", code):
            continue
        vals.append(f"('{c['id']}'::uuid, '{code}')")
    if not vals:
        return {"updated": 0}
    t.script(
        iter(
            [
                (
                    "BEGIN;"
                    + chr(10)
                    + "CREATE TEMP TABLE ws_lang (id uuid PRIMARY KEY, lang text);"
                    + chr(10)
                    + f"INSERT INTO ws_lang VALUES {','.join(vals)};"
                    + chr(10)
                    + "UPDATE community.communities c SET primary_language = w.lang, version = c.version + 1, updated_at = now() "
                    + "FROM ws_lang w WHERE c.id = w.id AND c.primary_language IS NULL;"
                    + chr(10)
                    + "COMMIT;"
                    + chr(10)
                ).encode()
            ]
        )
    )
    n = t.query("select count(*) from community.communities where primary_language is not null")[0][0]
    return {"communities_with_language": int(n), "seed_rows": len(vals)}


def unload(t: Target, out: Path, log: Callable[[str], None]) -> dict[str, int]:
    """Delete the rows this manifest describes (by primary key), children first.

    A row that live (non-manifest) data still references through a foreign key,
    such as an audit entry the app wrote about a seeded community, is KEPT
    rather than deleted together with that data; the kept counts are reported."""
    op = out / "operational"
    man = _manifest(out)
    counts: dict[str, int] = {}
    for schema in reversed(SCHEMAS):
        tables = _tables(man, schema)
        if not tables:
            continue
        pks = _primary_keys(t, schema)
        for table in reversed(_fk_order(t, schema, tables)):
            key = pks.get(table, [])
            if len(key) != 1:
                raise RuntimeError(f"{schema}.{table}: needs a single-column primary key for unload")
            k = key[0]
            # Children of other tables in this manifest were deleted before (children first), so a
            # remaining reference is live data. For self-references (replies, thread roots) ignore
            # rows of this same batch, which go away in the same statement.
            guard = "".join(
                f' AND NOT EXISTS (SELECT 1 FROM {child} c WHERE c."{col}" = t."{k}"'
                + (
                    f' AND NOT EXISTS (SELECT 1 FROM ws_ids w WHERE w.id = c."{k}"))'
                    if child in (f"{schema}.{table}", table)
                    else ")"
                )
                for child, col in _referencing(t, schema, table)
            )

            def body(schema: str = schema, table: str = table, k: str = k, guard: str = guard) -> Iterator[bytes]:
                yield b"BEGIN;\nCREATE TEMP TABLE ws_ids (id uuid PRIMARY KEY);\nCOPY ws_ids FROM STDIN;\n"
                buf: list[str] = []
                for r in read_rows(op / schema, table):
                    buf.append(r[k])
                    if len(buf) >= 5000:
                        yield ("\n".join(buf) + "\n").encode()
                        buf = []
                if buf:
                    yield ("\n".join(buf) + "\n").encode()
                yield (
                    f'\\.\nDELETE FROM "{schema}"."{table}" t USING ws_ids i WHERE t."{k}" = i.id{guard};\n'
                    f'\\pset tuples_only on\nSELECT \'kept\', count(*) FROM "{schema}"."{table}" t '
                    f'JOIN ws_ids i ON t."{k}" = i.id;\nCOMMIT;\n'
                ).encode()

            res = t.script(body())
            kept = next((int(x.split("|")[-1]) for x in res.splitlines() if "kept" in x), 0)
            counts[f"{schema}.{table}"] = man["tables"][f"{schema}.{table}"]["rows"] - kept
            log(f"unloaded {schema}.{table}" + (f" (kept {kept} referenced by live data)" if kept else ""))
    return counts
