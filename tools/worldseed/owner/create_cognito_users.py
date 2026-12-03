"""OWNER-RUN ONLY: create pre-confirmed Cognito users for WorldSeed demo personas.

This calls real AWS with your credentials; coding agents never run it.

    $env:WORLDSEED_DEMO_PASSWORD = '<meets the pool policy>'
    python create_cognito_users.py --accounts <reports>/demo-accounts.json \
        --subs <reports>/demo-accounts-subs.jsonl --aws-profile default \
        --region ap-southeast-1 --user-pool-id <pool id>

Per user: AdminCreateUser (MessageAction=SUPPRESS, email_verified=true; the
`.test` domain never receives mail) then AdminSetUserPassword(Permanent=True).
Results are appended to the --subs JSONL as {email, sub}; a rerun skips them,
so the script can be stopped (Ctrl+C) and resumed. Botocore adaptive retries
pace the calls under the Cognito request-rate quotas. The password is read
from the environment only and never printed or written.
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import threading
import time
from concurrent.futures import FIRST_COMPLETED, ThreadPoolExecutor, wait
from pathlib import Path

import boto3  # type: ignore[import-untyped]
from botocore.config import Config  # type: ignore[import-untyped]
from botocore.exceptions import ClientError  # type: ignore[import-untyped]

FATAL = {
    "AccessDeniedException",
    "NotAuthorizedException",
    "ResourceNotFoundException",
    "InvalidPasswordException",
    "UnrecognizedClientException",
    "ExpiredTokenException",
}
MAX_ERRORS = 50


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--accounts", type=Path, required=True)
    ap.add_argument("--subs", type=Path, required=True)
    ap.add_argument("--aws-profile", required=True)
    ap.add_argument("--region", required=True)
    ap.add_argument("--user-pool-id", required=True)
    ap.add_argument("--workers", type=int, default=8)
    args = ap.parse_args()

    password = os.environ.get("WORLDSEED_DEMO_PASSWORD", "")
    if not password:
        print("Set WORLDSEED_DEMO_PASSWORD first (it is never written to disk).", file=sys.stderr)
        return 2
    emails = [a["email"] for a in json.loads(args.accounts.read_text(encoding="utf8"))]
    done: set[str] = set()
    if args.subs.exists():
        done = {json.loads(x)["email"] for x in args.subs.read_text(encoding="utf8").splitlines() if x.strip()}
    todo = [e for e in emails if e not in done]
    print(f"planned {len(emails)}, already created {len(done)}, to create {len(todo)}", flush=True)
    if not todo:
        return 0

    client = boto3.Session(profile_name=args.aws_profile, region_name=args.region).client(
        "cognito-idp",
        config=Config(retries={"max_attempts": 15, "mode": "adaptive"}, max_pool_connections=args.workers * 2),
    )
    pool = args.user_pool_id
    lock = threading.Lock()
    stop = threading.Event()
    errors: list[str] = []
    out = open(args.subs, "a", encoding="utf8")  # noqa: SIM115 - closed in finally

    def create(email: str) -> bool:
        if stop.is_set():
            return False
        try:
            attrs = client.admin_create_user(
                UserPoolId=pool,
                Username=email,
                UserAttributes=[{"Name": "email", "Value": email}, {"Name": "email_verified", "Value": "true"}],
                MessageAction="SUPPRESS",
            )["User"]["Attributes"]
        except ClientError as e:
            if e.response["Error"]["Code"] != "UsernameExistsException":
                raise
            attrs = client.admin_get_user(UserPoolId=pool, Username=email)["UserAttributes"]
        sub = next(a["Value"] for a in attrs if a["Name"] == "sub")
        client.admin_set_user_password(UserPoolId=pool, Username=email, Password=password, Permanent=True)
        with lock:
            out.write(json.dumps({"email": email, "sub": sub}) + "\n")
            out.flush()
        return True

    start = time.monotonic()
    ok = 0
    try:
        with ThreadPoolExecutor(args.workers) as ex:
            it = iter(todo)
            running = {ex.submit(create, e): e for e in (next(it, None) for _ in range(args.workers * 2)) if e}
            while running:
                finished, _ = wait(running, return_when=FIRST_COMPLETED)
                for f in finished:
                    email = running.pop(f)
                    exc = f.exception()
                    if exc is None:
                        if not f.result():
                            continue
                        ok += 1
                    else:
                        code = exc.response["Error"]["Code"] if isinstance(exc, ClientError) else type(exc).__name__
                        errors.append(f"{email}: {code}")
                        if code in FATAL or len(errors) >= MAX_ERRORS:
                            print(f"stopping: {code} ({len(errors)} errors)", file=sys.stderr, flush=True)
                            stop.set()
                    if ok and ok % 500 == 0:
                        rate = ok / (time.monotonic() - start)
                        eta = (len(todo) - ok) / rate / 60 if rate else 0
                        print(f"created {ok}/{len(todo)}  {rate:.1f}/s  eta {eta:.0f} min", flush=True)
                    nxt = None if stop.is_set() else next(it, None)
                    if nxt:
                        running[ex.submit(create, nxt)] = nxt
    except KeyboardInterrupt:
        stop.set()
        print("interrupted; rerun to resume", file=sys.stderr)
    finally:
        out.close()
    print(f"done: created {ok} this run, {len(errors)} errors -> {args.subs}", flush=True)
    for line in errors[:20]:
        print("  " + line, file=sys.stderr)
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
