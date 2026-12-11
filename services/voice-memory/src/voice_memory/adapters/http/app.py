"""HTTP adapter (contracts/voice-memory-api.md). Public routes sit behind the
BFF and re-verify the Identity access token themselves; the actor is always
the verified user. Bodies of meetings are never logged.

The live stream (`/events`) carries metadata only (status, item ids and
versions, coverage counters); clients fetch the durable state through the
API, so a reconnect never loses anything.
"""

from __future__ import annotations

import asyncio
import json
import logging
import time
import uuid
from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import asynccontextmanager
from datetime import datetime
from typing import Annotated, Any, Literal

from fastapi import Depends, FastAPI, Query, Request
from fastapi.responses import JSONResponse, Response, StreamingResponse
from pydantic import BaseModel, Field

from glitch_ai.asgi import FASTAPI_TELEMETRY_OFF, ObservabilityMiddleware
from glitch_ai.auth.verifier import AuthError, check_forward_headers
from glitch_ai.clients.errors import AuthorityUnavailable, InvalidRequest
from glitch_ai.clients.http import NotFound, Unavailable
from glitch_ai.clients.identity import InactiveUser
from glitch_ai.guard.ratelimit import Limit
from glitch_ai.ops import mount_ops
from glitch_ai.speech.tts import TtsUnavailable
from glitch_ai.tracing import inject
from voice_memory.adapters.postgres.store import SessionConflict
from voice_memory.application.ask import AnswerUnavailable, Unanswerable
from voice_memory.application.notes import (
    BadCursor,
    DecisionForbidden,
    InvalidMove,
    ItemNotFound,
    NotAParticipant,
    NotTrackable,
)
from voice_memory.application.sessions import (
    AccessDenied,
    AiDisabledHere,
    CaptureDisabled,
    NotInVoice,
    NotReady,
    SessionGone,
    session_json,
)
from voice_memory.container import Container
from voice_memory.domain.session import DONE, LIVE, Decision
from voice_memory.metrics import metrics

log = logging.getLogger("voice_memory.http")

SESSION_LIMIT = Limit(capacity=5, per_second=5 / 60)
CONSENT_LIMIT = Limit(capacity=20, per_second=0.5)
ASK_LIMIT = Limit(capacity=10, per_second=10 / 60)
WRITE_LIMIT = Limit(capacity=30, per_second=0.5)
ACTIONS_LIMIT = Limit(capacity=20, per_second=0.5)
EVENTS_POLL_S = 3.0
EVENTS_RECHECK_S = 15.0

_ERRORS: tuple[tuple[type[Exception], int, str, str], ...] = (
    (NotInVoice, 403, "not_in_voice", "join the voice channel first"),
    (AccessDenied, 403, "access_denied", "not allowed"),
    (AiDisabledHere, 403, "ai_disabled", "AI features are turned off for this channel"),
    (CaptureDisabled, 503, "capture_disabled", "meeting notes are temporarily turned off"),
    (SessionGone, 404, "session_not_found", "meeting not found"),
    (ItemNotFound, 404, "item_not_found", "item not found"),
    (NotFound, 404, "not_found", "not found"),
    (SessionConflict, 409, "conflict", "it changed meanwhile, reload and retry"),
    (NotReady, 409, "not_ready", "not possible in the meeting's current state"),
    (InvalidMove, 409, "invalid_transition", "this item cannot move to that state"),
    (NotAParticipant, 422, "assignee_invalid", "the assignee must be a meeting participant"),
    (DecisionForbidden, 403, "decision_forbidden", "only a participant or a channel manager can decide on this item"),
    (NotTrackable, 403, "not_trackable", "only the assignee or the confirmer can tick this action item"),
    (BadCursor, 400, "invalid_cursor", "invalid cursor"),
    (TtsUnavailable, 503, "tts_unavailable", "spoken briefings are unavailable right now"),
    (Unanswerable, 422, "invalid_question", "ask a question of at most 500 characters"),
    (AnswerUnavailable, 503, "answer_unavailable", "the assistant is temporarily unavailable"),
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


def _traceparent() -> str | None:
    carrier: dict[str, str] = {}
    inject(carrier)
    return carrier.get("traceparent")


async def _limit(c: Container, scope: str, key: str, limit: Limit) -> None:
    try:
        d = await c.rate.hit(scope, key, limit)
    except Exception:
        return  # Redis down: the limiter alone does not fail requests
    if not d.allowed:
        raise ApiError(
            429, "rate_limited", "too many requests", {"Retry-After": str(max(1, (d.retry_after_ms + 999) // 1000))}
        )


def _sse(event: str, data: dict[str, Any]) -> bytes:
    return f"event: {event}\ndata: {json.dumps(data, ensure_ascii=False, separators=(',', ':'))}\n\n".encode()


class SessionBody(BaseModel):
    channel_id: str
    title: str | None = Field(default=None, max_length=120)


class ConsentBody(BaseModel):
    decision: Literal["GRANTED", "DECLINED", "WITHDRAWN"]


class AskBody(BaseModel):
    question: str = Field(min_length=1, max_length=500)
    include_chat: bool = False


class CatchUpBody(BaseModel):
    since_ms: int = Field(default=0, ge=0)


class BriefingBody(BaseModel):
    language: Literal["vi", "en"] | None = None


class DoneBody(BaseModel):
    done: bool
    expected_version: int = Field(ge=1)


class ConfirmBody(BaseModel):
    state: Literal["CONFIRMED_BY_USER", "REVOKED", "CONFIRMED", "REJECTED"]
    expected_version: int = Field(ge=1)
    assignee_id: str | None = None


def create_app(build: Callable[[], Awaitable[Container]]) -> FastAPI:
    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        app.state.container = await build()
        try:
            yield
        finally:
            await app.state.container.aclose()

    app = FastAPI(
        title="GLITCH Voice Memory",
        version="1",
        lifespan=lifespan,
        docs_url=None,
        redoc_url=None,
        telemetry=FASTAPI_TELEMETRY_OFF,  # type: ignore[arg-type]
    )
    app.add_middleware(ObservabilityMiddleware, service="voice-memory")
    mount_ops(app, "voice-memory")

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
            {"status": "ok" if ok else "degraded", "checks": checks, "capture_enabled": c.settings.capture_enabled},
            status_code=200 if ok else 503,
        )

    # ---- live control (AI-11 §4) ---------------------------------------------
    @app.post("/v1/meetings")
    async def request_session(
        body: SessionBody, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> JSONResponse:
        await _limit(c, "session", user_id, SESSION_LIMIT)
        view, created = await c.sessions.request(user_id, _uuid(body.channel_id, "channel_id"), body.title)
        return JSONResponse(view.to_json(), status_code=201 if created else 200)

    @app.get("/v1/meetings/channels/{channel_id}/live")
    async def channel_live(
        channel_id: str, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> dict[str, Any]:
        view = await c.sessions.live_view(user_id, _uuid(channel_id, "channel_id"))
        return {"session": view.to_json() if view else None, "capture_enabled": c.settings.capture_enabled}

    @app.post("/v1/meetings/{session_id}/consent")
    async def consent(
        session_id: str,
        body: ConsentBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> dict[str, Any]:
        await _limit(c, "consent", user_id, CONSENT_LIMIT)
        view = await c.sessions.decide(user_id, _uuid(session_id, "session_id"), Decision(body.decision))
        return view.to_json()

    @app.post("/v1/meetings/{session_id}/stop")
    async def stop(
        session_id: str, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> dict[str, Any]:
        return session_json(await c.sessions.stop(user_id, _uuid(session_id, "session_id")), me=user_id)

    # ---- history and reading (AI-11 §8, §9) -------------------------------------
    @app.get("/v1/meetings/channels/{channel_id}")
    async def history(
        channel_id: str,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        limit: Annotated[int, Query(ge=1, le=50)] = 20,
        before: Annotated[str | None, Query(max_length=80)] = None,
    ) -> dict[str, Any]:
        cursor: tuple[datetime, str] | None = None
        if before:
            ts, _, sid = before.partition("|")
            try:
                cursor = (datetime.fromisoformat(ts), _uuid(sid, "before"))
            except ValueError as e:
                raise ApiError(400, "invalid_input", "invalid cursor") from e
        items = await c.sessions.history(user_id, _uuid(channel_id, "channel_id"), before=cursor, limit=limit)
        nxt = f"{items[-1]['created_at']}|{items[-1]['id']}" if len(items) == limit else None
        return {"items": items, "next": nxt}

    @app.get("/v1/meetings/{session_id}")
    async def report(
        session_id: str, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> dict[str, Any]:
        a = await c.sessions.access(user_id, _uuid(session_id, "session_id"))
        return await c.notes.report(a)

    @app.get("/v1/meetings/{session_id}/transcript")
    async def transcript(
        session_id: str,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        from_ms: Annotated[int, Query(ge=0)] = 0,
        limit: Annotated[int, Query(ge=1, le=500)] = 200,
    ) -> dict[str, Any]:
        a = await c.sessions.access(user_id, _uuid(session_id, "session_id"))
        return await c.notes.transcript(a, from_ms=from_ms, limit=limit)

    @app.post("/v1/meetings/{session_id}/ask")
    async def ask(
        session_id: str,
        body: AskBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> dict[str, Any]:
        await _limit(c, "ask", user_id, ASK_LIMIT)
        a = await c.sessions.access(user_id, _uuid(session_id, "session_id"))
        return (await c.asker.ask(a, body.question, include_chat=body.include_chat)).to_json()

    @app.post("/v1/meetings/{session_id}/catch-up")
    async def catch_up(
        session_id: str,
        body: CatchUpBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> dict[str, Any]:
        await _limit(c, "ask", user_id, ASK_LIMIT)
        a = await c.sessions.access(user_id, _uuid(session_id, "session_id"))
        return (await c.asker.catch_up(a, body.since_ms)).to_json()

    # ---- confirm / publish / delete (AI-11 §10) -------------------------------------
    @app.post("/v1/meetings/{session_id}/items/{item_id}/confirm")
    async def confirm(
        session_id: str,
        item_id: str,
        body: ConfirmBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> dict[str, Any]:
        await _limit(c, "write", user_id, WRITE_LIMIT)
        a = await c.sessions.access(user_id, _uuid(session_id, "session_id"))
        return await c.notes.confirm(
            a,
            _uuid(item_id, "item_id"),
            to_state=body.state,
            expected_version=body.expected_version,
            assignee_id=_uuid(body.assignee_id, "assignee_id") if body.assignee_id else None,
            traceparent=_traceparent(),
        )

    @app.post("/v1/meetings/{session_id}/briefing/audio")
    async def briefing_audio(
        session_id: str,
        body: BriefingBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> Response:
        """Spoken briefing as a WAV, synthesized locally per request and never stored."""
        await _limit(c, "ask", user_id, ASK_LIMIT)
        a = await c.sessions.access(user_id, _uuid(session_id, "session_id"))
        if c.tts is None:
            raise TtsUnavailable("disabled")
        text, lang = await c.notes.briefing(a, body.language)
        started = time.perf_counter()
        try:
            speech = await c.tts.synthesize(text, lang)
        except TtsUnavailable:
            metrics.tts.labels(lang, "unavailable").inc()
            raise
        except Exception:
            metrics.tts.labels(lang, "error").inc()
            raise
        metrics.tts.labels(lang, "ok").inc()
        metrics.tts_seconds.observe(time.perf_counter() - started)
        return Response(
            content=speech.wav,
            media_type="audio/wav",
            headers={"Cache-Control": "no-store", "X-Briefing-Language": lang},
        )

    @app.post("/v1/meetings/{session_id}/items/{item_id}/done")
    async def done(
        session_id: str,
        item_id: str,
        body: DoneBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> dict[str, Any]:
        await _limit(c, "write", user_id, WRITE_LIMIT)
        a = await c.sessions.access(user_id, _uuid(session_id, "session_id"))
        return await c.notes.set_done(
            a, _uuid(item_id, "item_id"), done=body.done, expected_version=body.expected_version
        )

    @app.get("/v1/meetings/me/action-items")
    async def my_action_items(
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        status: Literal["open", "done"] = "open",
        limit: Annotated[int, Query(ge=1, le=50)] = 20,
        cursor: Annotated[str | None, Query(max_length=200)] = None,
    ) -> dict[str, Any]:
        await _limit(c, "actions", user_id, ACTIONS_LIMIT)  # each page re-checks access per meeting
        return await c.notes.my_actions(user_id, done=status == "done", limit=limit, cursor=cursor)

    @app.post("/v1/meetings/{session_id}/publish")
    async def publish(
        session_id: str, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> dict[str, Any]:
        await _limit(c, "write", user_id, WRITE_LIMIT)
        s = await c.sessions.publish(user_id, _uuid(session_id, "session_id"), traceparent=_traceparent())
        return session_json(s, me=user_id)

    @app.delete("/v1/meetings/{session_id}")
    async def delete(
        session_id: str, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> JSONResponse:
        await _limit(c, "write", user_id, WRITE_LIMIT)
        s = await c.sessions.delete(user_id, _uuid(session_id, "session_id"))
        return JSONResponse({"id": s.id, "status": s.status.value}, status_code=202)

    # ---- live notes stream (metadata only) ------------------------------------------
    @app.get("/v1/meetings/{session_id}/events")
    async def events(
        session_id: str,
        request: Request,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> StreamingResponse:
        sid = _uuid(session_id, "session_id")
        await c.sessions.access(user_id, sid)

        async def stream() -> AsyncIterator[bytes]:
            last: dict[str, Any] = {}
            last_check = time.monotonic()
            while True:
                if await request.is_disconnected():
                    return
                if time.monotonic() - last_check >= EVENTS_RECHECK_S:
                    last_check = time.monotonic()
                    try:
                        await c.sessions.access(user_id, sid)
                    except (SessionGone, AccessDenied):
                        yield _sse("end", {"reason": "ACCESS_ENDED"})
                        return
                try:
                    s = await c.store.get(sid)
                    if s is None:
                        yield _sse("end", {"reason": "DELETED"})
                        return
                    items = await c.store.items(sid)
                    cov = await c.store.coverage(sid)
                except asyncio.CancelledError:
                    raise
                except Exception:
                    yield _sse("error", {"error": "unavailable"})
                    await asyncio.sleep(EVENTS_POLL_S)
                    continue
                state = {
                    "status": s.status.value,
                    "end_reason": s.end_reason,
                    "capture_epoch": s.capture_epoch,
                    "segments": cov["segments"],
                    "items": sorted(f"{i.id}:{i.version}" for i in items),
                }
                if state != last:
                    yield _sse(
                        "notes",
                        {
                            "status": state["status"],
                            "end_reason": state["end_reason"],
                            "segments": state["segments"],
                            "items_changed": len(set(state["items"]) - set(last.get("items", []))),
                        },
                    )
                    last = state
                else:
                    yield b": ping\n\n"
                if s.status not in LIVE and s.status in DONE:
                    yield _sse("end", {"reason": s.status.value})
                    return
                await asyncio.sleep(EVENTS_POLL_S)

        return StreamingResponse(
            stream(),
            media_type="text/event-stream",
            headers={"Cache-Control": "no-cache, no-transform", "X-Accel-Buffering": "no"},
        )

    return app
