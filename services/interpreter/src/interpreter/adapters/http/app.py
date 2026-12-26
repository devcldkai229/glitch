"""HTTP adapter (contracts/interpreter-api.md). Public routes sit behind the
BFF (and Traefik `/interpreter` with ForwardAuth) and re-verify the access
token themselves. The verified token is forwarded **only** to Messaging and
Identity, so they decide what this user may read; it is never logged."""

from __future__ import annotations

import asyncio
import json
import logging
import time
import uuid
from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import asynccontextmanager
from typing import Annotated, Any, Literal

from fastapi import Depends, FastAPI, Query, Request
from fastapi.responses import JSONResponse, StreamingResponse
from pydantic import BaseModel, Field

from glitch_ai.asgi import FASTAPI_TELEMETRY_OFF, ObservabilityMiddleware
from glitch_ai.auth.verifier import AuthError, check_forward_headers
from glitch_ai.clients.errors import AuthorityUnavailable, InvalidRequest
from glitch_ai.clients.identity import InactiveUser
from glitch_ai.guard.ratelimit import Limit
from glitch_ai.ops import mount_ops
from glitch_ai.speech.languages import SUPPORTED, LanguageUnsupported
from interpreter.adapters.outbound.clients import NotFound, Unavailable
from interpreter.adapters.postgres.store import SessionConflict
from interpreter.application.sessions import AccessDenied, AiDisabledHere, NotInVoice, SessionGone
from interpreter.application.translate_message import AiDisabled, TooLong, TranslateInput
from interpreter.application.translator import TranslationUnavailable
from interpreter.container import Container
from interpreter.domain.session import LIVE, Decision
from interpreter.metrics import metrics

log = logging.getLogger("interpreter.http")

TRANSLATE_LIMIT = Limit(capacity=20, per_second=0.5)  # ~30/min, bursts of 20
SESSION_LIMIT = Limit(capacity=5, per_second=5 / 60)
CONSENT_LIMIT = Limit(capacity=20, per_second=0.5)
REPLAY_S = 30
RECHECK_S = 15
WANT_EVERY_S = 10

# (exception, status, code, message)
_ERRORS: tuple[tuple[type[Exception], int, str, str], ...] = (
    (NotInVoice, 403, "not_in_voice", "join the voice channel first"),
    (AccessDenied, 403, "access_denied", "not allowed"),
    (AiDisabledHere, 403, "ai_disabled", "AI features are turned off for this channel"),
    (AiDisabled, 403, "ai_disabled", "AI features are turned off for this channel"),
    (PermissionError, 404, "not_found", "message not found"),
    (SessionGone, 404, "session_not_found", "speech session not found"),
    (NotFound, 404, "not_found", "not found"),
    (SessionConflict, 409, "session_conflict", "the session changed, retry"),
    (TooLong, 413, "message_too_long", "message is too long to translate"),
    (LanguageUnsupported, 422, "language_unsupported", "set your profile language to English or Vietnamese"),
    (TranslationUnavailable, 503, "translation_unavailable", "translation is temporarily unavailable"),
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


def container(request: Request) -> Container:
    c: Container = request.app.state.container
    return c


async def principal(request: Request, c: Annotated[Container, Depends(container)]) -> str:
    """Verified access token -> ACTIVE user id."""
    claims = await c.verifier.verify(request.headers.get("authorization"))
    check_forward_headers(claims, request.headers)
    user = await c.users.resolve(claims.issuer, claims.subject)
    return user.id


def bearer(request: Request) -> str:
    return request.headers.get("authorization", "")


async def _limit(c: Container, scope: str, key: str, limit: Limit) -> None:
    try:
        d = await c.rate.hit(scope, key, limit)
    except Exception:
        return  # Redis down: the limiter alone does not fail requests
    if not d.allowed:
        raise ApiError(
            429, "rate_limited", "too many requests", {"Retry-After": str(max(1, (d.retry_after_ms + 999) // 1000))}
        )


def _sse(event: str, data: dict[str, Any], entry_id: str | None = None) -> bytes:
    head = f"id: {entry_id}\n" if entry_id else ""
    return f"{head}event: {event}\ndata: {json.dumps(data, ensure_ascii=False, separators=(',', ':'))}\n\n".encode()


class TranslateBody(BaseModel):
    channel_id: str
    message_id: str
    target_language: str | None = Field(default=None, max_length=16)


class SessionBody(BaseModel):
    channel_id: str


class ConsentBody(BaseModel):
    decision: Literal["GRANTED", "DECLINED", "WITHDRAWN"]


def create_app(build: Callable[[], Awaitable[Container]]) -> FastAPI:
    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        app.state.container = await build()
        try:
            yield
        finally:
            await app.state.container.aclose()

    app = FastAPI(
        title="GLITCH Interpreter",
        version="1",
        lifespan=lifespan,
        docs_url=None,
        redoc_url=None,
        telemetry=FASTAPI_TELEMETRY_OFF,  # type: ignore[arg-type]
    )
    app.add_middleware(ObservabilityMiddleware, service="interpreter")
    mount_ops(app, "interpreter")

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
        return JSONResponse({"status": "ok" if ok else "degraded", "checks": checks}, status_code=200 if ok else 503)

    # ---- message translation (AI-10 §3.3) ---------------------------------
    @app.get("/v1/translate/languages")
    async def languages(
        c: Annotated[Container, Depends(container)],
        _user_id: Annotated[str, Depends(principal)],
        auth: Annotated[str, Depends(bearer)],
    ) -> dict[str, Any]:
        try:
            target: str | None = await c.translate.target_language(auth, None)
        except LanguageUnsupported:
            target = None
        return {"supported": list(SUPPORTED), "profile_language": target}

    @app.post("/v1/translate")
    async def translate(
        body: TranslateBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        auth: Annotated[str, Depends(bearer)],
    ) -> dict[str, Any]:
        await _limit(c, "translate", user_id, TRANSLATE_LIMIT)
        return await c.translate.run(
            TranslateInput(
                user_id=user_id,
                bearer=auth,
                channel_id=_uuid(body.channel_id, "channel_id"),
                message_id=_uuid(body.message_id, "message_id"),
                target=body.target_language,
            )
        )

    # ---- live sessions (AI-10 §4-§6) ----------------------------------------
    @app.post("/v1/speech/sessions")
    async def request_session(
        body: SessionBody, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> JSONResponse:
        await _limit(c, "session", user_id, SESSION_LIMIT)
        view, created = await c.sessions.request(user_id, _uuid(body.channel_id, "channel_id"))
        return JSONResponse(view.to_json(), status_code=201 if created else 200)

    @app.get("/v1/speech/channels/{channel_id}/session")
    async def channel_session(
        channel_id: str, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> dict[str, Any]:
        view = await c.sessions.by_channel(user_id, _uuid(channel_id, "channel_id"))
        return {"session": view.to_json() if view else None}

    @app.get("/v1/speech/sessions/{session_id}")
    async def get_session(
        session_id: str, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> dict[str, Any]:
        return (await c.sessions.view(user_id, _uuid(session_id, "session_id"))).to_json()

    @app.post("/v1/speech/sessions/{session_id}/consent")
    async def consent(
        session_id: str,
        body: ConsentBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> dict[str, Any]:
        await _limit(c, "consent", user_id, CONSENT_LIMIT)
        view = await c.sessions.decide(user_id, _uuid(session_id, "session_id"), Decision(body.decision))
        return view.to_json()

    @app.post("/v1/speech/sessions/{session_id}/stop")
    async def stop(
        session_id: str, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> dict[str, Any]:
        return (await c.sessions.stop(user_id, _uuid(session_id, "session_id"))).to_json()

    @app.get("/v1/speech/sessions/{session_id}/captions")
    async def captions(
        session_id: str,
        request: Request,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        auth: Annotated[str, Depends(bearer)],
        mode: Literal["original", "translated"] = "translated",
        lang: Annotated[str | None, Query(max_length=16)] = None,
    ) -> StreamingResponse:
        sid = _uuid(session_id, "session_id")
        s, granted_at = await c.sessions.listener_since(user_id, sid)
        target = await c.translate.target_language(auth, lang) if mode == "translated" else None
        since_ms = max(int(time.time() * 1000) - REPLAY_S * 1000, int(granted_at.timestamp() * 1000))
        log.info("caption listener", extra={"session_id": sid, "mode": mode})

        async def stream() -> AsyncIterator[bytes]:
            after = f"{since_ms}-0"
            status = s.status
            yield _sse("status", {"status": status.value, "language": target, "mode": mode})
            last_check = last_want = time.monotonic()
            if target:
                await c.bus.want(sid, target)
            while True:
                if await request.is_disconnected():
                    return
                now = time.monotonic()
                if now - last_check >= RECHECK_S:
                    last_check = now
                    try:
                        fresh, _ = await c.sessions.listener_since(user_id, sid)
                    except (SessionGone, NotInVoice, AccessDenied):
                        current = await c.store.get(sid)
                        yield _sse("end", {"reason": current.end_reason if current else "ENDED"})
                        metrics.delivery.labels(mode, "closed").inc()
                        return
                    if fresh.status != status:
                        status = fresh.status
                        yield _sse("status", {"status": status.value})
                    if status not in LIVE:
                        yield _sse("end", {"reason": fresh.end_reason})
                        return
                    yield b": ping\n\n"
                if target and now - last_want >= WANT_EVERY_S:
                    last_want = now
                    await c.bus.want(sid, target)
                try:
                    entries = await c.bus.read(sid, target, after, block_ms=2000)
                except asyncio.CancelledError:
                    raise
                except Exception:
                    yield _sse("error", {"error": "unavailable"})
                    await asyncio.sleep(2)
                    continue
                for entry_id, data in entries:
                    after = entry_id
                    if data.get("participant_id") and data.get("capture_epoch") is not None:
                        yield _sse("caption", data, entry_id)

        return StreamingResponse(
            stream(),
            media_type="text/event-stream",
            headers={"Cache-Control": "no-cache, no-transform", "X-Accel-Buffering": "no"},
        )

    return app
