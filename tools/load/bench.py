"""Stopwatch for every read API on the local database, without real accounts.

  uv run --no-project --with "pyjwt[crypto]" python tools/load/bench.py up [--cache]
  uv run --no-project --with "pyjwt[crypto]" python tools/load/bench.py stopwatch [--n 5] [--out FILE]
  uv run --no-project --with "pyjwt[crypto]" python tools/load/bench.py burst SERVICE:PATH ... [--c 200] [--secs 6]
  python tools/load/bench.py down

`up` starts its own copies of the Go APIs (binaries in BENCH_DIR/bin, ports
+10000, 127.0.0.1 only) with a signing key made for this run, so it can act as
synthetic WorldSeed users. It reads no env file and never uses the real
signing key; the normal services do not accept its tokens. It connects as
the temporary role `glitch_bench` (random password, dropped by `down`).
Only GET requests are sent. Numbers depend on the machine: compare runs, do
not quote them as production latency.
"""
from __future__ import annotations

import argparse
import http.client
import json
import os
import secrets
import statistics
import subprocess
import time
from pathlib import Path

BENCH = Path(os.environ.get("BENCH_DIR", "E:/glitch-bench"))
STATE = BENCH / "state.json"
ISSUER_SQL = "select oidc_issuer from identity.user_profiles group by 1 order by count(*) desc limit 1"
PORTS = {"identity": 18081, "community": 18082, "messaging": 18083, "notification": 18085, "subscription": 18086, "media": 18087,
         "cosmetics": 18091, "publishing": 18092, "broadcast": 18093, "commerce": 18094}


def psql(sql: str) -> str:
    r = subprocess.run(["docker", "exec", "-i", "glitch-postgres", "psql", "-U", "glitch", "-d", "glitch", "-v", "ON_ERROR_STOP=1", "-qtA"],
                       input=sql, capture_output=True, text=True, encoding="utf-8")
    if r.returncode:
        raise SystemExit(r.stderr)
    return r.stdout.strip()


def up(cache: bool) -> None:
    from cryptography.hazmat.primitives import serialization
    from cryptography.hazmat.primitives.asymmetric import rsa

    if STATE.exists():
        raise SystemExit("already up (run down first)")
    pw = secrets.token_hex(16)
    psql("DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='glitch_bench') THEN CREATE ROLE glitch_bench LOGIN; END IF; END $$;"
         f"ALTER ROLE glitch_bench PASSWORD '{pw}';" + "".join(f"GRANT {r}_app TO glitch_bench;" for r in PORTS))
    key = rsa.generate_private_key(public_exponent=65537, key_size=2048)
    pem = BENCH / "bench-signing.pem"
    pem.write_bytes(key.private_bytes(serialization.Encoding.PEM, serialization.PrivateFormat.PKCS8, serialization.NoEncryption()))
    k = {n: secrets.token_hex(24) for n in ["identity", "community", "messaging", "subscription", "quota", "media", "broadcast", "commerce", "publishing",
                                            "deletion", "retention", "bot", "lens", "payment", "events", "cosmetics", "livekit"]}
    issuer = psql(ISSUER_SQL)
    env = {n: v for n, v in os.environ.items() if n.upper() in ("SYSTEMROOT", "PATH", "TEMP", "TMP", "USERPROFILE", "LOCALAPPDATA")}
    env.update({
        "AUTH_ISSUER": issuer, "AUTH_CLIENT_ID": "glitch-web", "JWKS_URL": "http://127.0.0.1:18081/.well-known/jwks.json",
        "AUTH_SIGNING_KEY_FILE": str(pem), "SMTP_ADDR": "localhost:1025", "SMTP_FROM": "GLITCH <no-reply@glitch.local>",
        "HTTP_BIND": "127.0.0.1", "GRPC_BIND": "127.0.0.1", "REDIS_URL": "redis://127.0.0.1:6379/9", "REDIS_LIVE_URL": "redis://127.0.0.1:6380/9", "LOG_LEVEL": "warn",
        "IDENTITY_INTERNAL_URL": "http://127.0.0.1:18081", "IDENTITY_INTERNAL_API_KEY": k["identity"], "IDENTITY_GRPC_ADDR": "127.0.0.1:19081",
        "COMMUNITY_INTERNAL_URL": "http://127.0.0.1:18082", "COMMUNITY_INTERNAL_API_KEY": k["community"], "COMMUNITY_GRPC_ADDR": "127.0.0.1:19082",
        "MESSAGING_INTERNAL_URL": "http://127.0.0.1:18083", "MESSAGING_INTERNAL_API_KEY": k["messaging"], "MESSAGING_CONTENT_DELETION_KEY": k["deletion"],
        "MESSAGING_RETENTION_KEY": k["retention"], "MESSAGING_BOT_KEY": k["bot"], "MESSAGING_LENS_KEY": k["lens"],
        "SUBSCRIPTION_INTERNAL_URL": "http://127.0.0.1:18086", "SUBSCRIPTION_INTERNAL_API_KEY": k["subscription"], "SUBSCRIPTION_QUOTA_KEY": k["quota"],
        "PAYMENT_INTERNAL_URL": "http://127.0.0.1:18096", "PAYMENT_INTERNAL_API_KEY": k["payment"], "SUBSCRIPTION_PAYMENT_EVENTS_KEY": k["events"],
        "MEDIA_INTERNAL_URL": "http://127.0.0.1:18087", "MEDIA_INTERNAL_API_KEY": k["media"], "COSMETICS_INTERNAL_API_KEY": k["cosmetics"],
        "BROADCAST_INTERNAL_URL": "http://127.0.0.1:18093", "BROADCAST_INTERNAL_API_KEY": k["broadcast"],
        "COMMERCE_INTERNAL_API_KEY": k["commerce"], "PUBLISHING_INTERNAL_API_KEY": k["publishing"], "COSMETICS_SYNC_CATALOG": "0",
        "LIVEKIT_API_URL": "http://127.0.0.1:7880", "LIVEKIT_PUBLIC_URL": "ws://rtc.localhost", "LIVEKIT_API_KEY": "bench", "LIVEKIT_API_SECRET": k["livekit"], "LIVE_GRANT_SECRET": k["broadcast"],
        "S3_MODE": "localstack", "S3_ENDPOINT": "http://127.0.0.1:4566", "S3_PRESIGN_ENDPOINT": "http://127.0.0.1:4566",
        "S3_BUCKET": "bench", "S3_QUARANTINE_BUCKET": "bench", "S3_REGION": "ap-southeast-1", "S3_ACCESS_KEY_ID": "test", "S3_SECRET_ACCESS_KEY": "test",
        "SLOW_QUERY_MS": "100",
    })
    if cache:
        env.update({"CACHE_REDIS_ADDRS": ",".join(f"127.0.0.1:{p}" for p in range(7001, 7007)), "CACHE_REDIS_HOST_REMAP": "1"})
    for extra in os.environ.get("BENCH_ENV", "").split():
        a, b = extra.split("=", 1)
        env[a] = b
    pids = {}
    (BENCH / "logs").mkdir(exist_ok=True)
    for svc, port in PORTS.items():
        exe = BENCH / "bin" / f"{svc}.exe"
        if not exe.exists():
            print("skip", svc)
            continue
        e = {**env, "PORT": str(port), "METRICS_ADDR": f"127.0.0.1:{port + 5000}",
             "DATABASE_URL": f"postgres://glitch_bench:{pw}@127.0.0.1:{os.environ.get('PGPORT', '5434')}/glitch?sslmode=disable&search_path={svc}"}
        if svc in ("identity", "community"):
            e["GRPC_PORT"] = str(port + 1000)
        log = open(BENCH / "logs" / f"{svc}.log", "w")
        pids[svc] = subprocess.Popen([str(exe)], env=e, stdout=log, stderr=log, creationflags=0x08000000).pid
        if svc == "identity":
            time.sleep(1.5)
    STATE.write_text(json.dumps({"pids": pids, "issuer": issuer, "pem": str(pem)}))
    time.sleep(3)
    for svc in pids:
        try:
            c = http.client.HTTPConnection("127.0.0.1", PORTS[svc], timeout=3)
            c.request("GET", "/health/live")
            print(svc, c.getresponse().status)
        except OSError as err:
            print(svc, "DOWN", err, (BENCH / "logs" / f"{svc}.log").read_text()[-300:])


def down() -> None:
    if STATE.exists():
        st = json.loads(STATE.read_text())
        for svc, pid in st["pids"].items():  # only a process that still runs our binary
            subprocess.run(["taskkill", "/F", "/FI", f"PID eq {pid}", "/FI", f"IMAGENAME eq {svc}.exe"], capture_output=True)
        Path(st["pem"]).unlink(missing_ok=True)
        STATE.unlink()
    psql("DO $$ BEGIN IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='glitch_bench') THEN DROP ROLE glitch_bench; END IF; END $$;")
    print("down")


def token(user_id: str) -> str:
    import jwt

    st = json.loads(STATE.read_text())
    c = http.client.HTTPConnection("127.0.0.1", 18081, timeout=5)
    c.request("GET", "/.well-known/jwks.json")
    kid = json.loads(c.getresponse().read())["keys"][0]["kid"]
    sub = psql(f"select oidc_subject from identity.user_profiles where id='{user_id}'")
    now = int(time.time())
    return jwt.encode({"iss": st["issuer"], "sub": sub, "token_use": "access", "client_id": "glitch-web", "auth_time": now, "iat": now, "nbf": now, "exp": now + 3600},
                      Path(st["pem"]).read_bytes(), "RS256", headers={"kid": kid, "typ": "at+jwt"})


def fixtures() -> dict[str, str]:
    """The heaviest synthetic rows: the worst case is what we time."""
    f = BENCH / "fixtures.json"
    if f.exists():
        return json.loads(f.read_text())
    iss = psql(ISSUER_SQL)
    big = psql("select id from community.communities where state='ACTIVE' and visibility='PUBLIC' order by member_count desc limit 1")
    ids = {
        "user": psql(f"""select m.user_id from community.community_memberships m join identity.user_profiles p on p.id=m.user_id
                          where m.status='ACTIVE' and p.status='ACTIVE' and p.oidc_issuer='{iss}' group by 1 order by count(*) desc limit 1"""),
        "big_community": big,
        "owner": psql(f"select owner_user_id from community.communities where id='{big}'"),
        "channel": psql(f"""select s.channel_id from messaging.channel_sequences s join community.channels c on c.id=s.channel_id
                             where c.community_id='{big}' and c.state='ACTIVE' and c.channel_type='TEXT' order by last_seq desc limit 1"""),
        "followed": psql("select user_id from identity.user_follow_stats order by followers_count desc limit 1"),
        "glint": psql("select glint_id from publishing.glint_comments group by 1 order by count(*) desc limit 1"),
    }
    ids["message"] = psql(f"select id from messaging.messages where channel_id='{ids['channel']}' and status='ACTIVE' order by channel_seq desc limit 1")
    ids["thread"] = psql(f"select root_message_id from messaging.threads where channel_id='{ids['channel']}' order by reply_count desc limit 1")
    f.write_text(json.dumps(ids, indent=1))
    return ids


def cases(x: dict[str, str]) -> list[tuple[str, str, str]]:
    c, ch, u = x["big_community"], x["channel"], x["user"]
    return [(s, who, p) for s, who, ps in [
        ("identity", "user", ["/me", "/me/preferences", "/me/interests", "/me/sessions", "/me/blocks", "/me/follow-stats", "/me/friends", "/me/friends/summary", "/me/follows",
                              f"/users/{x['followed']}", f"/me/follows/{x['followed']}", "/users/handle-availability?handle=glitchbench"]),
        ("community", "user", ["/v1/me/communities", "/v1/me/home-index", "/v1/communities/discover?limit=24", "/v1/communities/discover?limit=24&q=game",
                               "/v1/discovery/communities?limit=24", "/v1/discovery/discussions?limit=20", "/v1/discovery/pulse", "/v1/discovery/languages"]),
        ("community", "owner", [f"/v1/communities/{c}", f"/v1/communities/{c}/preview", f"/v1/communities/{c}/channels", f"/v1/communities/{c}/me/permissions",
                                f"/v1/communities/{c}/members?limit=50", f"/v1/communities/{c}/members?limit=50&q=an", f"/v1/communities/{c}/roles", f"/v1/communities/{c}/bans",
                                f"/v1/communities/{c}/invites", f"/v1/communities/{c}/join-requests", f"/v1/communities/{c}/audit-log", f"/v1/channels/{ch}"]),
        ("messaging", "owner", [f"/v1/channels/{ch}/messages?limit=50", f"/v1/channels/{ch}/messages/{x['message']}", f"/v1/channels/{ch}/pins", f"/v1/channels/{ch}/threads",
                                f"/v1/threads/{x['thread']}/messages", f"/v1/communities/{c}/reports", "/v1/sticker-packs", "/v1/stickers/search?q=cat"]),
        ("messaging", "user", ["/v1/dms", "/v1/dms/unread", "/v1/me/sticker-recents"]),
        ("notification", "user", ["/v1/notifications?limit=30", "/v1/notifications/unread-count", "/v1/notification-preferences"]),
        ("subscription", "user", ["/v1/plans", "/v1/me/billing", f"/v1/invoices?subscriber_type=USER&subscriber_id={u}", f"/v1/usage?subscriber_type=USER&subscriber_id={u}&feature=ai.ask"]),
        ("publishing", "user", ["/v1/flow", "/v1/flow?sort=top", "/v1/me/glints", "/v1/me/bookmarks", "/v1/me/collections", f"/v1/users/{u}/glints", f"/v1/communities/{c}/glints",
                                f"/v1/glints/{x['glint']}", f"/v1/glints/{x['glint']}/comments", f"/v1/glints/{x['glint']}/relays", "/v1/meta"]),
        ("commerce", "user", ["/v1/wallet", "/v1/gifts", "/v1/leaderboards?period=week&side=supporters", "/v1/leaderboards?period=all&side=creators", "/v1/leaderboards/hall?period=week&side=supporters", f"/v1/leaderboards/titles?user_ids={u}", "/v1/me/gift-receipts"]),
        ("cosmetics", "user", ["/v1/catalog", "/v1/me/inventory", "/v1/me/loadout"]),
        ("broadcast", "user", ["/v1/broadcasts/live", "/v1/me/broadcasts", f"/v1/communities/{c}/broadcasts/live"]),
        ("media", "user", ["/v1/voice/live", "/v1/voice/me"]),
    ] for p in ps]


def get(conn: http.client.HTTPConnection, path: str, tok: str) -> tuple[int, float, int]:
    t = time.perf_counter()
    conn.request("GET", path, headers={"Authorization": f"Bearer {tok}"})
    r = conn.getresponse()
    n = len(r.read())
    return r.status, (time.perf_counter() - t) * 1000, n


def stopwatch(n: int, out: str | None) -> None:
    x = fixtures()
    toks = {w: token(x[w]) for w in ("user", "owner")}
    rows = []
    for svc, who, path in cases(x):
        conn = http.client.HTTPConnection("127.0.0.1", PORTS[svc], timeout=20)
        ms, st, size = [], 0, 0
        for _ in range(n):
            try:
                st, d, size = get(conn, path, toks[who])
            except OSError:
                st, d = 0, 20000.0
                conn = http.client.HTTPConnection("127.0.0.1", PORTS[svc], timeout=20)
            ms.append(d)
            if d > 5000:
                break
        for name, v in x.items():
            path = path.replace(v, "{" + name + "}")
        rows.append({"svc": svc, "path": path, "status": st, "first": ms[0], "median": statistics.median(ms), "bytes": size})
    rows.sort(key=lambda r: -r["median"])
    for r in rows:
        print(f"{r['median']:9.1f} ms  first {r['first']:8.1f}  {r['status']}  {r['bytes']:>7}B  {r['svc']} {r['path']}")
    if out:
        Path(out).write_text(json.dumps(rows, indent=1))


def burst(targets: list[str], c: int, secs: int, who: str) -> None:
    """Many clients ask for the same thing at the same moment (k6). A target is SERVICE:PATH with {fixture} names."""
    from common import K6

    x = fixtures()
    tok = BENCH / "bench-token.txt"
    tok.write_text(token(x[who]))
    script = Path(__file__).parent / "k6" / "burst.js"
    try:
        for t in targets:
            svc, path = t.split(":", 1)
            real = path
            for name, v in x.items():
                real = real.replace("{" + name + "}", v)
            env = {**os.environ, "URL": f"http://127.0.0.1:{PORTS[svc]}{real}", "TOKEN_FILE": str(tok), "VUS": str(c), "DURATION": f"{secs}s",
                   "NAME": f"{svc} {path}", "K6_NO_USAGE_REPORT": "true"}
            r = subprocess.run([K6, "run", "--quiet", str(script)], env=env, capture_output=True, text=True, encoding="utf-8")
            print(r.stdout.strip() or r.stderr[-400:], flush=True)
    finally:
        tok.unlink(missing_ok=True)


def main() -> None:
    p = argparse.ArgumentParser()
    p.add_argument("cmd", choices=["up", "down", "stopwatch", "burst"])
    p.add_argument("args", nargs="*")
    p.add_argument("--cache", action="store_true")
    p.add_argument("--n", type=int, default=5)
    p.add_argument("--c", type=int, default=200)
    p.add_argument("--secs", type=int, default=6)
    p.add_argument("--who", default="user")
    p.add_argument("--out")
    a = p.parse_args()
    if a.cmd == "up":
        up(a.cache)
    elif a.cmd == "down":
        down()
    elif a.cmd == "stopwatch":
        stopwatch(a.n, a.out)
    else:
        burst(a.args, a.c, a.secs, a.who)


if __name__ == "__main__":
    main()
