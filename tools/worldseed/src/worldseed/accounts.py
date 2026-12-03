"""Demo logins for seed personas: pre-confirmed Cognito users bound to seed profiles.

Three steps, and the agent runs none of the AWS ones:
1. `accounts plan`  picks N seed personas (or `--all`: every profile that still
   has a login, i.e. not DELETED) and writes reports/demo-accounts.json.
2. The owner runs owner/create_cognito_users.py with their own AWS profile. For
   each persona it calls AdminCreateUser (invitation suppressed,
   email_verified=true) and AdminSetUserPassword (permanent), so no sign-up or
   verification step is needed. The password comes only from
   WORLDSEED_DEMO_PASSWORD and is never written to disk. The script appends
   only {email, sub} to reports/demo-accounts-subs.jsonl and resumes from it.
3. `accounts bind` rebinds those seed profiles in the LOCAL database to
   (cognito issuer, sub); `accounts unbind` restores the seed identity.

Emails use the reserved `.test` TLD, so nothing is ever delivered. Cognito
users cost nothing until they sign in (MAU); `--count` is capped at 1000,
`--all` is the explicit opt-in for the whole population.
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
ISSUER_RE = re.compile(r"^https://cognito-idp\.[a-z0-9-]+\.amazonaws\.com/[A-Za-z0-9_-]+$")


OWNER_SCRIPT = Path(__file__).resolve().parents[2] / "owner" / "create_cognito_users.py"
SUBS_FILE = "demo-accounts-subs.jsonl"
BIND_BATCH = 5000


def email_for(handle: str) -> str:
    """handle -> deliverable-looking address; Cognito rejects leading, trailing or doubled dots."""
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
    stale = rep / "create-demo-accounts.ps1"  # superseded by the owner script
    if stale.exists():
        stale.unlink()
    return {
        "accounts": len(accounts),
        "file": str(rep / "demo-accounts.json"),
        "owner_command": (
            f"python {OWNER_SCRIPT} --accounts {rep / 'demo-accounts.json'} --subs {rep / SUBS_FILE} "
            "--aws-profile <profile> --region <region> --user-pool-id <pool id>"
        ),
    }


def read_subs(rep: Path) -> dict[str, str]:
    """email -> sub from the owner script's JSONL (or the legacy JSON map)."""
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


def bind(t: Target, out: Path, issuer: str) -> dict[str, Any]:
    if not ISSUER_RE.match(issuer):
        raise SystemExit("--issuer must look like https://cognito-idp.<region>.amazonaws.com/<pool id>")
    rep = out / "reports"
    accounts = json.loads((rep / "demo-accounts.json").read_text(encoding="utf8"))
    subs = read_subs(rep)
    if not subs:
        raise SystemExit(f"no subs in {rep / SUBS_FILE}: run the owner script first")
    uuid_re = re.compile(r"^[0-9a-f-]{36}$")
    pairs = [(a["user_id"], subs[a["email"]]) for a in accounts if uuid_re.match(subs.get(a["email"], ""))]
    if not pairs:
        raise SystemExit("no created accounts to bind")
    for i in range(0, len(pairs), BIND_BATCH):
        rows = ",".join(f"('{u}'::uuid, '{sub}')" for u, sub in pairs[i : i + BIND_BATCH])
        t.script(
            iter(
                [
                    (
                        "BEGIN;\n"
                        f"CREATE TEMP TABLE ws_bind (id uuid, sub text) ON COMMIT DROP;\n"
                        f"INSERT INTO ws_bind VALUES {rows};\n"
                        # A Cognito sub already bound to a real profile is never taken over.
                        f"UPDATE identity.user_profiles p SET oidc_issuer = '{issuer}', oidc_subject = b.sub, "
                        f"updated_at = now() FROM ws_bind b WHERE p.id = b.id AND p.oidc_issuer = '{SEED_ISSUER}' "
                        "AND NOT EXISTS (SELECT 1 FROM identity.user_profiles q "
                        f"WHERE q.oidc_issuer = '{issuer}' AND q.oidc_subject = b.sub);\n"
                        "COMMIT;\n"
                    ).encode()
                ]
            )
        )
    ids = {u for u, _ in pairs}
    bound = sum(
        1 for (pid,) in t.query(f"select id from identity.user_profiles where oidc_issuer = '{issuer}'") if pid in ids
    )
    return {"bound": bound, "requested": len(pairs), "planned": len(accounts)}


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
