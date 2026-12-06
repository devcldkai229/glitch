"""Demo logins for seed personas, created in Identity's own tables (GL-ADR-065).

Cognito is retired: nothing here, and no owner step, calls AWS.
1. `accounts plan`  picks N seed personas (or `--all`: every profile that still
   has a login, i.e. not DELETED) and writes reports/demo-accounts.json.
2. `accounts subs`  gives every planned persona a login id in
   reports/demo-accounts-subs.jsonl: the sub it already had on Cognito when it
   was created there before (so bound subjects never change), otherwise its
   profile id. No database, no network.
3. The owner runs Identity's `go run ./cmd/migrate-accounts -subs ... -demo ...`
   with WORLDSEED_DEMO_PASSWORD in the environment. It creates pre-verified
   accounts (one shared argon2id hash) and binds the seed profiles to them in
   the LOCAL database, in one transaction. The password is never written.
   `accounts unbind` restores the seed identity of the profiles.

Emails use the reserved `.test` TLD, so nothing is ever delivered. `--count`
is capped at 1000; `--all` is the explicit opt-in for the whole population.
"""

from __future__ import annotations

import json
import re
from pathlib import Path
from typing import Any

from .core import SEED_ISSUER
from .load import Target
from .shards import read_rows

MAX_ACCOUNTS = 1000
DOMAIN = "demo.glitch.test"
SUBS_FILE = "demo-accounts-subs.jsonl"
UUID_RE = re.compile(r"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")


def email_for(handle: str) -> str:
    """handle -> deliverable-looking address without leading, trailing or doubled dots."""
    local = re.sub(r"\.{2,}", ".", handle.replace("_", ".")).strip(".")
    return f"{local}@{DOMAIN}"


def plan(out: Path, count: int, everyone: bool = False) -> dict[str, Any]:
    if not everyone and not 1 <= count <= MAX_ACCOUNTS:
        raise SystemExit(f"--count must be 1..{MAX_ACCOUNTS} (or pass --all)")
    op = out / "operational"

    # A DELETED account has no login; every other status keeps one (Identity decides access).
    def wanted(status: str) -> bool:
        return status != "DELETED" if everyone else status == "ACTIVE"

    profiles = {r["id"]: r for r in read_rows(op / "identity", "user_profiles") if wanted(r["status"])}
    if everyone:
        count = len(profiles)
    activity: dict[str, int] = {}
    for m in read_rows(op / "messaging", "messages"):
        if m["author_user_id"] in profiles:
            activity[m["author_user_id"]] = activity.get(m["author_user_id"], 0) + 1
    owners = {c["owner_user_id"] for c in read_rows(op / "community", "communities")}
    # Busiest posters first, at least a quarter community owners, mixed locales.
    ranked = sorted(profiles, key=lambda u: (-activity.get(u, 0), u))
    pick: list[str] = [u for u in ranked if u in owners][: max(1, count // 4)]
    by_locale: dict[str, int] = {}
    for u in ranked:
        if len(pick) >= count:
            break
        if count >= len(profiles):  # everyone: no locale balancing needed
            if u not in pick:
                pick.append(u)
            continue
        if len(pick) >= count:
            break
        loc = profiles[u]["locale"]
        if u in pick or by_locale.get(loc, 0) >= max(2, int(count * 0.6)):
            continue
        by_locale[loc] = by_locale.get(loc, 0) + 1
        pick.append(u)
    accounts = [
        {
            "user_id": u,
            "handle": profiles[u]["handle"],
            "display_name": profiles[u]["display_name"],
            "locale": profiles[u]["locale"],
            "status": profiles[u]["status"],
            "messages": activity.get(u, 0),
            "owner": u in owners,
            "email": email_for(profiles[u]["handle"]),
        }
        for u in pick[:count]
    ]
    rep = out / "reports"
    rep.mkdir(parents=True, exist_ok=True)
    (rep / "demo-accounts.json").write_text(json.dumps(accounts, ensure_ascii=False, indent=1), encoding="utf8")
    return {
        "accounts": len(accounts),
        "file": str(rep / "demo-accounts.json"),
        "next": "worldseed accounts subs --profile <profile>",
    }


def read_subs(rep: Path) -> dict[str, str]:
    """email -> sub from reports/demo-accounts-subs.jsonl (or the legacy JSON map)."""
    subs: dict[str, str] = {}
    legacy = rep / "demo-accounts-subs.json"
    if legacy.exists():
        subs.update(json.loads(legacy.read_text(encoding="utf-8-sig")))
    jl = rep / SUBS_FILE
    if jl.exists():
        for line in jl.read_text(encoding="utf8").splitlines():
            if line.strip():
                rec = json.loads(line)
                subs[rec["email"]] = rec["sub"]
    return subs


def subs(out: Path) -> dict[str, Any]:
    """Give every planned persona a login id; existing (Cognito-era) subs are kept."""
    rep = out / "reports"
    accounts = json.loads((rep / "demo-accounts.json").read_text(encoding="utf8"))
    have = read_subs(rep)
    added = kept = 0
    with (rep / SUBS_FILE).open("a", encoding="utf8") as f:
        for a in accounts:
            if UUID_RE.match(have.get(a["email"], "")):
                kept += 1
            elif UUID_RE.match(a["user_id"]):
                f.write(json.dumps({"email": a["email"], "sub": a["user_id"]}) + "\n")
                added += 1
    return {"planned": len(accounts), "kept": kept, "added": added, "next": migrate_command(rep)}


def migrate_command(rep: Path) -> str:
    """The owner's command; Identity's tool refuses any non-local database."""
    return (
        "cd services/identity; $env:WORLDSEED_DEMO_PASSWORD='<password>'; "
        f"go run ./cmd/migrate-accounts -env-file <identity env file> -subs {rep / SUBS_FILE} "
        f"-demo {rep / 'demo-accounts.json'} -dry-run   # then again without -dry-run"
    )


def unbind(t: Target, out: Path, profile: str) -> dict[str, Any]:
    accounts = json.loads((out / "reports" / "demo-accounts.json").read_text(encoding="utf8"))
    idx = {r["id"]: r["oidc_subject"] for r in read_rows(out / "operational" / "identity", "user_profiles")}
    vals = ",".join(f"('{a['user_id']}'::uuid, '{idx[a['user_id']]}')" for a in accounts if a["user_id"] in idx)
    t.script(
        iter(
            [
                (
                    "BEGIN;\nCREATE TEMP TABLE ws_unbind (id uuid, sub text);\n"
                    f"INSERT INTO ws_unbind VALUES {vals};\n"
                    f"UPDATE identity.user_profiles p SET oidc_issuer = '{SEED_ISSUER}', oidc_subject = u.sub, updated_at = now() "
                    "FROM ws_unbind u WHERE p.id = u.id;\nCOMMIT;\n"
                ).encode()
            ]
        )
    )
    return {"unbound": len(accounts), "profile": profile}
