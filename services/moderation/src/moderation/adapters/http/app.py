"""HTTP adapter (contracts/moderation-api.md). Routes sit behind the BFF and
re-verify the Identity access token themselves; the actor is always the
verified user. Texts and word lists are never logged.
"""

from __future__ import annotations

import uuid
from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import asynccontextmanager
from datetime import datetime
from typing import Annotated, Any, Literal

from fastapi import Depends, FastAPI, Header, Query, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse
from pydantic import BaseModel, Field

from glitch_ai.asgi import FASTAPI_TELEMETRY_OFF, ObservabilityMiddleware
from glitch_ai.auth.verifier import AuthError, check_forward_headers
from glitch_ai.clients.errors import AuthorityUnavailable, InvalidRequest
from glitch_ai.clients.errors import NotFound as CommunityNotFound
from glitch_ai.clients.identity import InactiveUser
from glitch_ai.guard.ratelimit import Limit
from glitch_ai.ops import mount_ops
from moderation.adapters.postgres.store import VersionConflict
from moderation.application.service import Forbidden, InvalidInput, NotFoundError
from moderation.container import Container
from moderation.domain.policy import MAX_DOMAINS, MAX_WORDS

WRITE_LIMIT = Limit(capacity=30, per_second=0.5)

_ERRORS: tuple[tuple[type[Exception], int, str, str], ...] = (
    (NotFoundError, 404, "not_found", "not found"),
    (CommunityNotFound, 404, "not_found", "not found"),
    (Forbidden, 403, "forbidden", "not allowed"),
    (InvalidInput, 400, "invalid_input", "invalid request"),
    (InvalidRequest, 400, "invalid_input", "invalid request"),
    (RequestValidationError, 400, "invalid_input", "invalid request"),
    (VersionConflict, 412, "version_conflict", "it changed meanwhile, reload and retry"),
    (AuthorityUnavailable, 503, "unavailable", "a dependency is unavailable"),
    (InactiveUser, 403, "inactive", "account is not active"),
)


class ApiError(Exception):
    def __init__(self, status: int, code: str, message: str, headers: dict[str, str] | None = None) -> None:
        super().__init__(message)
        self.status, self.code, self.message, self.headers = status, code, message, headers or {}


def _uuid(value: str, field: str) -> str:
    try:
        return str(uuid.UUID(value))
    except ValueError as e:
        raise ApiError(400, "invalid_input", f"{field} must be a UUID") from e


def _if_match(value: str | None) -> int:
    if value is None:
        raise ApiError(428, "precondition_required", "If-Match with the current version is required")
    try:
        return int(value.strip().removeprefix("W/").strip('"'))
    except ValueError as e:
        raise ApiError(400, "invalid_input", "If-Match must be a version number") from e


def _cursor(value: str | None) -> tuple[datetime, str] | None:
    if not value:
        return None
    at, _, fid = value.partition("_")
    try:
        when = datetime.fromisoformat(at)
    except ValueError as e:
        raise ApiError(400, "invalid_input", "invalid cursor") from e
    if when.tzinfo is None:
        raise ApiError(400, "invalid_input", "invalid cursor")
    return when, _uuid(fid, "cursor")


def container(request: Request) -> Container:
    c: Container = request.app.state.container
    return c


async def principal(request: Request, c: Annotated[Container, Depends(container)]) -> str:
    """Verified access token -> ACTIVE user id."""
    claims = await c.verifier.verify(request.headers.get("authorization"))
    check_forward_headers(claims, request.headers)
    user = await c.users.resolve(claims.issuer, claims.subject)
    return user.id


async def _limit(c: Container, scope: str, key: str) -> None:
    try:
        d = await c.rate.hit(scope, key, WRITE_LIMIT)
    except Exception:
        return  # Redis down: the limiter alone does not fail requests
    if not d.allowed:
        wait = str(max(1, (d.retry_after_ms + 999) // 1000))
        raise ApiError(429, "rate_limited", "too many requests", {"Retry-After": wait})


class SettingsBody(BaseModel):
    mode: Literal["OFF", "FLAG", "AUTO_HIDE"]
    categories: list[Annotated[str, Field(max_length=32)]] = Field(max_length=10)
    blocked_words: list[Annotated[str, Field(max_length=128)]] = Field(default_factory=list, max_length=MAX_WORDS)
    blocked_domains: list[Annotated[str, Field(max_length=300)]] = Field(default_factory=list, max_length=MAX_DOMAINS)


class TryBody(BaseModel):
    text: str = Field(min_length=1, max_length=2000)


Caller = Annotated[str, Depends(principal)]
Deps = Annotated[Container, Depends(container)]


def create_app(build: Callable[[], Awaitable[Container]]) -> FastAPI:
    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        app.state.container = await build()
        try:
            yield
        finally:
            await app.state.container.aclose()

    app = FastAPI(
        title="GLITCH Moderation",
        version="1",
        lifespan=lifespan,
        docs_url=None,
        redoc_url=None,
        telemetry=FASTAPI_TELEMETRY_OFF,  # type: ignore[arg-type]
    )
    app.add_middleware(ObservabilityMiddleware, service="moderation")
    mount_ops(app, "moderation")

    @app.exception_handler(ApiError)
    async def _api_error(_: Request, e: ApiError) -> JSONResponse:
        return JSONResponse({"error": e.code, "message": e.message}, status_code=e.status, headers=e.headers)

    for exc, status, code, message in _ERRORS:

        def _make(status: int = status, code: str = code, message: str = message) -> Any:
            async def handler(_: Request, __: Exception) -> JSONResponse:
                return JSONResponse({"error": code, "message": message}, status_code=status)

            return handler

        app.add_exception_handler(exc, _make())

    @app.exception_handler(AuthError)
    async def _auth_error(_: Request, e: AuthError) -> JSONResponse:
        text = "invalid or missing access token" if e.status == 401 else "token verification temporarily unavailable"
        return JSONResponse({"error": e.code, "message": text}, status_code=e.status)

    @app.get("/health/live")
    async def live() -> dict[str, str]:
        return {"status": "ok"}

    @app.get("/health/ready")
    async def ready(c: Deps) -> JSONResponse:
        checks = {"postgres": await c.store.ping()}
        try:
            checks["redis"] = bool(await c.redis.ping())
        except Exception:
            checks["redis"] = False
        ok = all(checks.values())
        return JSONResponse(
            {
                "status": "ok" if ok else "degraded",
                "checks": checks,
                "enabled": c.settings.enabled,
                "ai_enabled": c.settings.ai_enabled,
            },
            status_code=200 if ok else 503,
        )

    # ---- #1 / #2 settings ----------------------------------------------------
    @app.get("/v1/communities/{community_id}/moderation")
    async def get_settings(community_id: str, c: Deps, user_id: Caller) -> JSONResponse:
        v = await c.service.get(user_id, _uuid(community_id, "community_id"))
        return JSONResponse(v.to_json(), headers={"ETag": f'"{v.settings.version}"'})

    @app.put("/v1/communities/{community_id}/moderation")
    async def put_settings(
        community_id: str,
        body: SettingsBody,
        c: Deps,
        user_id: Caller,
        if_match: Annotated[str | None, Header()] = None,
    ) -> JSONResponse:
        await _limit(c, "settings", user_id)
        v = await c.service.put(
            user_id,
            _uuid(community_id, "community_id"),
            mode=body.mode,
            categories=body.categories,
            blocked_words=body.blocked_words,
            blocked_domains=body.blocked_domains,
            if_match=_if_match(if_match),
        )
        return JSONResponse(v.to_json(), headers={"ETag": f'"{v.settings.version}"'})

    # ---- #3 findings -----------------------------------------------------------
    @app.get("/v1/communities/{community_id}/moderation/findings")
    async def findings(
        community_id: str,
        c: Deps,
        user_id: Caller,
        cursor: Annotated[str | None, Query(max_length=100)] = None,
        limit: Annotated[int, Query(ge=1, le=50)] = 20,
    ) -> dict[str, Any]:
        rows = await c.service.findings(user_id, _uuid(community_id, "community_id"), _cursor(cursor), limit)
        more = f"{rows[-1].created_at.isoformat()}_{rows[-1].id}" if len(rows) == limit else None
        return {"items": [r.to_json() for r in rows], "next_cursor": more}

    # ---- #4 try a text -----------------------------------------------------------
    @app.post("/v1/communities/{community_id}/moderation/try")
    async def try_text(community_id: str, body: TryBody, c: Deps, user_id: Caller) -> dict[str, Any]:
        await _limit(c, "try", user_id)
        f = await c.service.try_text(user_id, _uuid(community_id, "community_id"), body.text)
        if f is None:
            return {"finding": None}
        return {"finding": {"stage": f.stage, "category": f.category, "score": round(f.score, 3), "action": f.action}}

    return app
