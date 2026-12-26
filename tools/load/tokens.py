"""Log in N demo accounts (Identity issues the tokens, GL-ADR-065) and keep their
access tokens for k6. Usage: WS_PASSWORD=... uv run --no-project python tools/load/tokens.py 40

Tokens go to OUT_DIR/tokens.json (outside the repo); they expire after
AUTH_ACCESS_TTL (15 min). Logins are paced (argon2id is slow by design): one every 300 ms.
"""
from __future__ import annotations

import json
import os
import sys
import time

sys.path.insert(0, os.path.dirname(__file__))
from common import DEMO, OUT_DIR, TOKENS, request  # noqa: E402


def main() -> None:
    n = int(sys.argv[1]) if len(sys.argv) > 1 else 40
    pw = os.environ["WS_PASSWORD"]
    accounts = [a for a in json.loads(DEMO.read_text(encoding="utf-8")) if a.get("email")]
    out = []
    for a in accounts:
        if len(out) >= n:
            break
        st, body = request("POST", "http://api.localhost/identity/auth/login", {"email": a["email"], "password": pw})
        if st == 200 and isinstance(body, dict) and body.get("access_token"):
            out.append({"email": a["email"], "user_id": a["user_id"], "token": body["access_token"]})
        time.sleep(0.3)
    OUT_DIR.mkdir(parents=True, exist_ok=True)
    TOKENS.write_text(json.dumps(out), encoding="utf-8")
    print(f"{len(out)} tokens -> {TOKENS}")


if __name__ == "__main__":
    main()
