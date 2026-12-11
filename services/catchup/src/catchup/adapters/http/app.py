"""HTTP adapter (contracts/catchup-api.md). Routes sit behind the BFF and
re-verify the Identity access token themselves; the actor is always the
verified user. Chat and digest text is never logged.
"""

from __future__ import annotations

import asyncio
import contextlib
import json
import uuid
from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import asynccontextmanager
from datetime import date
from typing import Annotated, Any, Literal

from fastapi import Depends, FastAPI, Header, Query, Request
from fastapi.responses import JSONResponse, Response, StreamingResponse
from pydantic import BaseModel, Field

from catchup.adapters.postgres.store import VersionConflict
from catchup.application.service import AiDisabled, InvalidInput, NotFoundError, today_for
from catchup.container import Container
from glitch_ai.asgi import FASTAPI_TELEMETRY_OFF, ObservabilityMiddleware
from glitch_ai.auth.verifier import AuthError, check_forward_headers
from glitch_ai.clients.errors import AuthorityUnavailable, InvalidRequest
from glitch_ai.clients.http import NotFound, Unavailable
from glitch_ai.clients.identity import InactiveUser
from glitch_ai.guard.ratelimit import Limit
from glitch_ai.ops import mount_ops

WRITE_LIMIT = Limit(capacity=30, per_second=0.5)
# A catch-up may call the model: 10 at once, then one every 10 s.
CATCHUP_LIMIT = Limit(capacity=10, per_second=0.1)

_ERRORS: tuple[tuple[type[Exception], int, str, str], ...] = (
    (NotFoundError, 404, "not_found", "not found"),
    (NotFound, 404, "not_found", "not found"),
    (AiDisabled, 403, "ai_disabled", "AI features are turned off for this community"),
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


def _if_match(value: str | None, *, required: bool) -> int | None:
    if value is None or value.strip() in ("", "*"):
        if required:
            raise ApiError(428, "precondition_required", "If-Match with the current version is required")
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


async def _limit(c: Container, scope: str, key: str, limit: Limit = WRITE_LIMIT) -> None:
    try:
        d = await c.rate.hit(scope, key, limit)
    except Exception:
        return  # Redis down: the limiter alone does not fail requests
    if not d.allowed:
        raise ApiError(
            429, "rate_limited", "too many requests", {"Retry-After": str(max(1, (d.retry_after_ms + 999) // 1000))}
        )


def _versioned(body: dict[str, Any], version: int, status: int = 200) -> JSONResponse:
    return JSONResponse(body, status_code=status, headers={"ETag": f'"{version}"'})


class SettingsBody(BaseModel):
    daily_enabled: bool
    delivery_local_time: str = Field(default="07:30", min_length=4, max_length=5)
    timezone: str = Field(default="Asia/Ho_Chi_Minh", min_length=1, max_length=64)
    language: Literal["vi", "en"] = "vi"


class FeedbackBody(BaseModel):
    rating: Literal[-1, 1]
    reason: Literal["INACCURATE", "MISSED_IMPORTANT", "TOO_LONG", "NOT_USEFUL"] | None = None


def _sse(event: str, data: dict[str, Any]) -> bytes:
    return f"event: {event}\ndata: {json.dumps(data, ensure_ascii=False)}\n\n".encode()


def create_app(build: Callable[[], Awaitable[Container]]) -> FastAPI:
    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        app.state.container = await build()
        try:
            yield
        finally:
            await app.state.container.aclose()

    app = FastAPI(
        title="GLITCH Catch-up",
        version="1",
        lifespan=lifespan,
        docs_url=None,
        redoc_url=None,
        telemetry=FASTAPI_TELEMETRY_OFF,  # type: ignore[arg-type]
    )
    app.add_middleware(ObservabilityMiddleware, service="catchup")
    mount_ops(app, "catchup")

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

    # ---- #1 catch-up of one community (JSON, or SSE with Accept: text/event-stream)
    @app.get("/v1/communities/{community_id}/catchup", response_model=None)
    async def catchup(
        community_id: str,
        request: Request,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> dict[str, Any] | StreamingResponse:
        cid = _uuid(community_id, "community_id")
        await _limit(c, "catchup", user_id, CATCHUP_LIMIT)
        if "text/event-stream" not in (request.headers.get("accept") or ""):
            return await c.service.catchup(user_id, cid)

        queue: asyncio.Queue[bytes | None] = asyncio.Queue()

        async def emit(event: str, data: dict[str, Any]) -> None:
            await queue.put(_sse(event, data))

        async def run() -> None:
            try:
                digest = await c.service.catchup(user_id, cid, emit=emit)
                await queue.put(_sse("digest", digest))
            except NotFoundError:
                await queue.put(_sse("error", {"error": "not_found"}))
            except AiDisabled:
                await queue.put(_sse("error", {"error": "ai_disabled"}))
            except Exception:
                await queue.put(_sse("error", {"error": "unavailable"}))
            finally:
                await queue.put(None)

        async def stream() -> AsyncIterator[bytes]:
            task = asyncio.create_task(run())
            try:
                while True:
                    try:
                        chunk = await asyncio.wait_for(queue.get(), timeout=15)
                    except TimeoutError:
                        yield b": keep-alive\n\n"
                        continue
                    if chunk is None:
                        break
                    yield chunk
            finally:
                if not task.done():
                    task.cancel()
                    with contextlib.suppress(asyncio.CancelledError, Exception):
                        await task

        return StreamingResponse(
            stream(),
            media_type="text/event-stream",
            headers={"Cache-Control": "no-store", "X-Accel-Buffering": "no"},
        )

    # ---- #2 overview for Home (code only) -----------------------------------
    @app.get("/v1/me/catchup/overview")
    async def overview(
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        community_id: Annotated[list[str] | None, Query(max_length=50)] = None,
    ) -> dict[str, Any]:
        ids = [_uuid(x, "community_id") for x in community_id or []]
        return {"items": await c.service.overview(user_id, ids)}

    # ---- #5 daily digest ---------------------------------------------------------
    @app.get("/v1/me/daily-digest")
    async def daily(
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        date_: Annotated[date | None, Query(alias="date")] = None,
    ) -> dict[str, Any]:
        day = date_ or today_for((await c.service.get_settings(user_id)).timezone)
        return await c.service.daily(user_id, day)

    # ---- #6 settings ---------------------------------------------------------------
    @app.get("/v1/me/catchup-settings")
    async def get_settings(
        c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> JSONResponse:
        s = await c.service.get_settings(user_id)
        return _versioned(s.to_json(), s.version)

    @app.put("/v1/me/catchup-settings")
    async def put_settings(
        body: SettingsBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        if_match: Annotated[str | None, Header()] = None,
    ) -> JSONResponse:
        await _limit(c, "settings", user_id)
        s = await c.service.put_settings(
            user_id,
            daily_enabled=body.daily_enabled,
            delivery_local_time=body.delivery_local_time,
            timezone=body.timezone,
            language=body.language,
            if_match=_if_match(if_match, required=False),
        )
        return _versioned(s.to_json(), s.version)

    # ---- #7 feedback -------------------------------------------------------------------
    @app.post("/v1/digests/{digest_id}/feedback", status_code=204)
    async def feedback(
        digest_id: str,
        body: FeedbackBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> Response:
        await _limit(c, "feedback", user_id)
        await c.service.feedback(user_id, _uuid(digest_id, "digest_id"), body.rating, body.reason)
        return Response(status_code=204)

    return app
