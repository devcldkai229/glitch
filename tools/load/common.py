"""Shared bits of the local load harness (GLITCH Live, M7).

Local only: every request goes to 127.0.0.1 with the Traefik Host header
(api.localhost, hls.localhost, ...). Access tokens are written to OUT_DIR
(outside the repository) and never printed.
"""
from __future__ import annotations

import json
import os
import subprocess
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

OUT_DIR = Path(os.environ.get("GLITCH_LOAD_DIR", r"E:\glitch-tools\load"))
TOKENS = OUT_DIR / "tokens.json"
ROOMS = OUT_DIR / "rooms.json"
RESULTS = OUT_DIR / "results"
K6 = os.environ.get("K6", r"E:\glitch-tools\k6\k6-v2.4.0-windows-amd64\k6.exe")
DEMO = Path(os.environ.get("GLITCH_DEMO_ACCOUNTS", r"E:\glitch-worldseed\S\reports\demo-accounts.json"))
# Load-test broadcasts are titled with this prefix so cleanup finds exactly them.
TITLE_PREFIX = "LOADTEST "


def request(method: str, url: str, body=None, token: str | None = None, timeout: float = 15):
    """HTTP through Traefik: url like http://api.localhost/broadcast/v1/... ."""
    u = urllib.parse.urlsplit(url)
    target = f"http://127.0.0.1{u.path}{'?' + u.query if u.query else ''}"
    headers = {"Host": u.hostname or "", "Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(target, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            raw = r.read()
            return r.status, (json.loads(raw) if raw[:1] in (b"{", b"[") else raw)
    except urllib.error.HTTPError as e:
        raw = e.read()
        try:
            return e.code, json.loads(raw)
        except ValueError:
            return e.code, raw


def psql(sql: str) -> subprocess.CompletedProcess:
    """Run SQL in the local glitch-postgres container (never anything else)."""
    return subprocess.run(["docker", "exec", "-i", "glitch-postgres", "psql", "-U", "glitch", "-d", "glitch", "-v", "ON_ERROR_STOP=1", "-qtA"],
                          input=sql, capture_output=True, text=True)
