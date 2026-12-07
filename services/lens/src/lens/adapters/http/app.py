"""HTTP adapter (contracts/lens-api.md). Routes sit behind the BFF and
re-verify the Identity access token themselves; the actor is always the
verified user. Questions, answers and file text are never logged.
"""

from __future__ import annotations

import hmac
import uuid
from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import asynccontextmanager
from typing import Annotated, Any

from fastapi import Depends, FastAPI, Header, Query, Request
from fastapi.responses import JSONResponse, Response
from pydantic import BaseModel, Field

from glitch_ai.asgi import FASTAPI_TELEMETRY_OFF, ObservabilityMiddleware
from glitch_ai.auth.verifier import AuthError, check_forward_headers
from glitch_ai.clients.errors import AuthorityUnavailable, InvalidRequest
from glitch_ai.clients.http import NotFound, Unavailable
from glitch_ai.clients.identity import InactiveUser
from glitch_ai.guard.budget import WorkloadBudgetExceeded
from glitch_ai.guard.ratelimit import Limit
from lens.adapters.postgres.store import NotFoundError, VersionConflict
from lens.application.service import AiDisabled, ConsentOutdated, Forbidden, InvalidInput
from lens.container import Container
from lens.metrics import metrics

WRITE_LIMIT = Limit(capacity=30, per_second=0.5)

_ERRORS: tuple[tuple[type[Exception], int, str, str], ...] = (
    (NotFoundError, 404, "not_found", "not found"),
    (NotFound, 404, "not_found", "not found"),
    (Forbidden, 403, "forbidden", "you cannot manage Lens in this channel"),
    (AiDisabled, 403, "ai_disabled", "AI features are turned off for this community or channel"),
    (ConsentOutdated, 400, "consent_outdated", "the consent text changed, show it again"),
    (InvalidInput, 400, "invalid_input", "invalid request"),
    (VersionConflict, 412, "version_conflict", "it changed meanwhile, reload and retry"),
    (Unavailable, 503, "unavailable", "a dependency is unavailable"),
    (AuthorityUnavailable, 503, "unavailable", "a dependency is unavailable"),
)


class ApiError(Exception):
    def __init__(self, status: int, code: str, message: str, headers: dict[str, str] | None = None) -> None:
        super().__init__(message)
        self.status, self.code, self.message, self.headers = status, code, message, headers or {}


def _uuid(value: str | None, field: str) -> str:
    try:
        return str(uuid.UUID(str(value)))
    except ValueError as e:
        raise ApiError(400, "invalid_input", f"{field} must be a UUID") from e


def _if_match(value: str | None) -> int | None:
    if value is None or value.strip() in ("", "*"):
        return None
    try:
        v = int(value.strip().strip('W/"').strip('"'))
    except ValueError as e:
        raise ApiError(400, "invalid_input", "If-Match must be a version number") from e
    if v < 0:
        raise ApiError(400, "invalid_input", "If-Match must be a version number")
    return v


def container(request: Request) -> Container:
    c: Container = request.app.state.container
    return c


async def principal(request: Request, c: Annotated[Container, Depends(container)]) -> str:
    """Verified access token -> ACTIVE user id."""
    claims = await c.verifier.verify(request.headers.get("authorization"))
    check_forward_headers(claims, request.headers)
    user = await c.users.resolve(claims.issuer, claims.subject)
    return user.id


def internal(request: Request, c: Annotated[Container, Depends(container)]) -> None:
    """Search only: LENS_INTERNAL_API_KEY, compared in constant time; unset → 503."""
    expected = c.settings.lens_internal_key
    if not expected:
        raise ApiError(503, "unavailable", "internal API not configured")
    got = request.headers.get("x-glitch-internal-key") or ""
    if not hmac.compare_digest(got.encode(), expected.encode()):
        raise ApiError(401, "unauthorized", "invalid internal key")


async def _limit(c: Container, scope: str, key: str, limit: Limit = WRITE_LIMIT) -> None:
    try:
        d = await c.rate.hit(scope, key, limit)
    except Exception:
        return  # Redis down: the limiter alone does not fail requests
    if not d.allowed:
        raise ApiError(
            429, "rate_limited", "too many requests", {"Retry-After": str(max(1, (d.retry_after_ms + 999) // 1000))}
        )


class SettingsBody(BaseModel):
    lens_enabled: bool
    cloud_for_private: bool = False
    consent_version: str = Field(default="", max_length=64)


class ChunksBody(BaseModel):
    artifact_id: str
    artifact_version: int = Field(ge=1)


def create_app(build: Callable[[], Awaitable[Container]]) -> FastAPI:
    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        app.state.container = await build()
        try:
            yield
        finally:
            await app.state.container.aclose()

    app = FastAPI(
        title="GLITCH Lens",
        version="1",
        lifespan=lifespan,
        docs_url=None,
        redoc_url=None,
        telemetry=FASTAPI_TELEMETRY_OFF,  # type: ignore[arg-type]
    )
    app.add_middleware(ObservabilityMiddleware, service="lens")

    @app.exception_handler(ApiError)
    async def _api_error(_: Request, e: ApiError) -> JSONResponse:
        return JSONResponse({"error": e.code, "message": e.message}, status_code=e.status, headers=e.headers)

    for exc, status, code, message in _ERRORS:

        def _make(status: int = status, code: str = code, message: str = message) -> Any:
            async def handler(_: Request, __: Exception) -> JSONResponse:
                return JSONResponse({"error": code, "message": message}, status_code=status)

            return handler

        app.add_exception_handler(exc, _make())

    @app.exception_handler(WorkloadBudgetExceeded)
    async def _budget(_: Request, e: WorkloadBudgetExceeded) -> JSONResponse:
        metrics.budget_refusals.labels(e.workload).inc()
        return JSONResponse(
            {"error": "budget_exceeded", "message": "the AI budget for this period is used up"},
            status_code=429,
            headers={"Retry-After": str(e.retry_after_s)},
        )

    @app.exception_handler(AuthError)
    async def _auth_error(_: Request, e: AuthError) -> JSONResponse:
        return JSONResponse(
            {
                "error": e.code,
                "message": "invalid or missing access token"
                if e.status == 401
                else "token verification temporarily unavailable",
            },
            status_code=e.status,
        )

    @app.exception_handler(InactiveUser)
    async def _inactive(_: Request, __: InactiveUser) -> JSONResponse:
        return JSONResponse({"error": "inactive", "message": "account is not active"}, status_code=403)

    @app.exception_handler(InvalidRequest)
    async def _invalid(_: Request, __: InvalidRequest) -> JSONResponse:
        return JSONResponse({"error": "invalid_input", "message": "invalid request"}, status_code=400)

    # ---- health ----------------------------------------------------------
    @app.get("/health/live")
    async def live() -> dict[str, str]:
        return {"status": "ok"}

    @app.get("/health/ready")
    async def ready(c: Annotated[Container, Depends(container)]) -> JSONResponse:
        checks = {"postgres": await c.store.ping()}
        try:
            checks["redis"] = bool(await c.redis.ping())
        except Exception:
            checks["redis"] = False
        ok = all(checks.values())
        return JSONResponse(
            {"status": "ok" if ok else "degraded", "checks": checks, "enabled": c.settings.enabled},
            status_code=200 if ok else 503,
        )

    # ---- #1 / #2 channel settings ---------------------------------------------
    @app.get("/v1/channels/{channel_id}/lens")
    async def get_lens(
        channel_id: str,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> JSONResponse:
        body = await c.service.get(user_id, _uuid(channel_id, "channel_id"))
        return JSONResponse(body, headers={"ETag": f'"{body["version"]}"', "Cache-Control": "no-store"})

    @app.put("/v1/channels/{channel_id}/lens")
    async def put_lens(
        channel_id: str,
        body: SettingsBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        if_match: Annotated[str | None, Header()] = None,
    ) -> JSONResponse:
        cid = _uuid(channel_id, "channel_id")
        await _limit(c, "settings", user_id)
        _, action = await c.service.put(
            user_id,
            cid,
            lens_enabled=body.lens_enabled,
            cloud_for_private=body.cloud_for_private,
            consent_version=body.consent_version,
            if_match=_if_match(if_match),
        )
        metrics.settings_changes.labels(action).inc()
        out = await c.service.get(user_id, cid)
        return JSONResponse(out, headers={"ETag": f'"{out["version"]}"', "Cache-Control": "no-store"})

    # ---- #3 sources ----------------------------------------------------------------
    @app.get("/v1/channels/{channel_id}/lens/sources")
    async def sources(
        channel_id: str,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        cursor: Annotated[str | None, Query()] = None,
        limit: Annotated[int, Query(ge=1, le=50)] = 20,
    ) -> dict[str, Any]:
        after = _uuid(cursor, "cursor") if cursor else None
        return await c.service.sources(user_id, _uuid(channel_id, "channel_id"), after, limit)

    # ---- #9 remove a source ------------------------------------------------------
    @app.delete("/v1/lens/bindings/{binding_id}", status_code=202)
    async def remove(
        binding_id: str,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> Response:
        await _limit(c, "remove", user_id)
        await c.service.remove(user_id, _uuid(binding_id, "binding_id"))
        return Response(status_code=202)

    # ---- internal: Search reads chunks (contracts/events-lens.md) ------------------
    @app.post("/internal/v1/artifacts/chunks", dependencies=[Depends(internal)])
    async def chunks(body: ChunksBody, c: Annotated[Container, Depends(container)]) -> dict[str, Any]:
        try:
            return await c.service.chunks(_uuid(body.artifact_id, "artifact_id"), body.artifact_version)
        except VersionConflict as e:  # superseded: Search acks the stale event and skips
            raise ApiError(409, "superseded", "a newer version of this artifact exists") from e

    return app
