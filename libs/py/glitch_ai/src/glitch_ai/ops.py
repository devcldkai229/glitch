"""The /ops/v1 read routes of an AI service, behind an ops token (GL-ADR-068,
contracts/ops/platform-ops.md)."""

from __future__ import annotations

import os
from typing import Any

from fastapi import FastAPI, Query, Request
from fastapi.responses import JSONResponse

from glitch_ai.auth.opsauth import OpsError, OpsIntrospector, OpsVerifier, authorize
from glitch_ai.opsflags import ops_flags

MAX_KEYS = 5000


class _Gate:
    """Verifies ops tokens for one service; unset configuration → 503."""

    def __init__(self) -> None:
        self._ready: tuple[OpsVerifier, OpsIntrospector] | None = None

    async def require(self, request: Request, permission: str) -> None:
        if self._ready is None:
            issuer = os.environ.get("AUTH_OPS_ISSUER", "").strip()
            if not issuer or not ops_flags.service_key:
                raise OpsError(503, "ops_disabled", "the ops realm is not configured")
            base = ops_flags.url
            self._ready = (
                OpsVerifier(issuer, f"{base}/internal/v1/ops/jwks", ops_flags.service_key),
                OpsIntrospector(f"{base}/internal/v1/ops/introspect", ops_flags.service_key),
            )
        verifier, introspector = self._ready
        await authorize(permission, request.headers, verifier, introspector)


async def budget_usage(redis: Any) -> list[dict[str, Any]]:
    """Spend counters of this Redis, largest first: `ai:budget:{community}:{yyyymm}`
    and `ai:budget:{workload}:{scope}:{period}`."""
    names: list[str] = []
    async for k in redis.scan_iter(match="ai:budget:*", count=500):
        names.append(k.decode() if isinstance(k, bytes) else str(k))
        if len(names) >= MAX_KEYS:
            break
    values = await redis.mget(names) if names else []
    out: list[dict[str, Any]] = []
    for k, v in zip(names, values, strict=True):
        parts = k.split(":")[2:]
        if len(parts) == 2:
            workload, scope, period = "ai.ask", parts[0], parts[1]
        elif len(parts) == 3:
            workload, scope, period = parts
        else:
            continue
        out.append({"workload": workload, "scope": scope, "period": period, "used": int(v or 0)})
    out.sort(key=lambda r: -int(r["used"]))
    return out[:500]


def mount_ops(app: FastAPI, service: str, *, lens_audit: bool = False) -> None:
    gate = _Gate()

    @app.exception_handler(OpsError)
    async def _ops_error(_: Request, e: OpsError) -> JSONResponse:
        return JSONResponse({"error": e.code, "message": str(e), **e.extra}, status_code=e.status)

    @app.get("/ops/v1/usage")
    async def usage(request: Request) -> JSONResponse:
        await gate.require(request, "ai.usage.read")
        await ops_flags.ensure()
        c = request.app.state.container
        redis = getattr(c, "redis", None)
        body = {
            "service": service,
            "stopped": ops_flags.stopped(),
            "routing": ops_flags.routing,
            "profiles": [{"name": p.name, "chain": list(p.chain)} for p in c.registry.config.profiles.values()],
            "budgets": await budget_usage(redis) if redis is not None else [],
        }
        return JSONResponse(body, headers={"Cache-Control": "no-store"})

    if lens_audit:

        @app.get("/ops/v1/lens-audit")
        async def audit(
            request: Request,
            channel_id: str = Query(pattern=r"^[0-9a-fA-F-]{36}$"),
            cursor: str | None = Query(default=None, pattern=r"^[0-9a-fA-F-]{36}$"),
            limit: int = Query(default=50, ge=1, le=100),
        ) -> JSONResponse:
            await gate.require(request, "ai.lens_audit.read")
            rows = await request.app.state.container.store.list_audit(channel_id, cursor, limit)
            items = [
                {
                    "id": r.id,
                    "at": r.at.isoformat(),
                    "actor_type": r.actor_type,
                    "actor_id": r.actor_id,
                    "action": r.action,
                    "target_type": r.target_type,
                    "target_id": r.target_id,
                    "reason": r.reason,
                    "details": r.details,
                }
                for r in rows
            ]
            body = {"items": items, "next_cursor": items[-1]["id"] if len(items) == limit else None}
            return JSONResponse(body, headers={"Cache-Control": "no-store"})
