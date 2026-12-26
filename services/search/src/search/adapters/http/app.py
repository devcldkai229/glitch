"""HTTP adapter (search §5). Public routes sit behind Traefik `/search`
(ForwardAuth + strip prefix) and re-verify the access token themselves;
`/internal/*` needs the internal key and is never routed at the edge."""

from __future__ import annotations

import hmac
import json
import logging
import uuid
from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import asynccontextmanager
from typing import Annotated, Any, Literal

from fastapi import Depends, FastAPI, Query, Request
from fastapi.responses import JSONResponse, PlainTextResponse, StreamingResponse
from prometheus_client import CONTENT_TYPE_LATEST, generate_latest
from pydantic import BaseModel, Field

from glitch_ai.asgi import FASTAPI_TELEMETRY_OFF, ObservabilityMiddleware
from glitch_ai.auth.verifier import AuthError, check_forward_headers
from glitch_ai.clients.errors import AuthorityUnavailable, InvalidRequest
from glitch_ai.clients.identity import InactiveUser
from glitch_ai.guard.ratelimit import Limit
from glitch_ai.ops import mount_ops
from search.application.ask import AskInput, InvalidQuestion, uuid7
from search.application.chunker import schedule_backfill
from search.application.hydrate import parse_time
from search.application.search_messages import InvalidQuery, SearchInput
from search.container import Container
from search.domain.timeparse import TimeRange

log = logging.getLogger("search.http")

SEARCH_LIMIT = Limit(capacity=30, per_second=1.0)  # ~60/min, bursts of 30
ASK_USER_LIMIT = Limit(capacity=5, per_second=10 / 60)  # 10/min
ASK_COMMUNITY_LIMIT = Limit(capacity=30, per_second=1.0)  # 60/min per community
OWNER_TTL_S = 900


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
    """Verified access token → ACTIVE user id."""
    claims = await c.verifier.verify(request.headers.get("authorization"))
    check_forward_headers(claims, request.headers)
    user = await c.users.resolve(claims.issuer, claims.subject)
    return user.id


def internal_key(request: Request, c: Annotated[Container, Depends(container)]) -> None:
    expected = c.settings.internal_key
    got = request.headers.get("x-glitch-internal-key", "")
    if not expected:
        raise ApiError(503, "unavailable", "internal API not configured")
    if not hmac.compare_digest(got.encode(), expected.encode()):
        raise ApiError(401, "unauthorized", "invalid internal key")


async def _limit(c: Container, scope: str, key: str, limit: Limit) -> None:
    try:
        d = await c.rate.hit(scope, key, limit)
    except Exception:
        return  # Redis down: do not fail requests on the limiter alone
    if not d.allowed:
        raise ApiError(
            429, "rate_limited", "too many requests", {"Retry-After": str(max(1, (d.retry_after_ms + 999) // 1000))}
        )


def _sse(event: str, data: dict[str, Any]) -> bytes:
    return f"event: {event}\ndata: {json.dumps(data, ensure_ascii=False, separators=(',', ':'))}\n\n".encode()


class AskBody(BaseModel):
    community_id: str
    question: str = Field(min_length=1, max_length=500)
    channel_ids: list[str] | None = Field(default=None, max_length=500)


class FeedbackBody(BaseModel):
    rating: Literal[-1, 1]
    issue_type: Literal["WRONG", "OUTDATED", "MISSING_CITATION", "UNAUTHORIZED"] | None = None


class TimeRangeBody(BaseModel):
    from_: str | None = Field(default=None, alias="from")
    to: str | None = None


class LensScope(BaseModel):
    """AI-9: Lens chunks of one channel, limited to what Lens serves now."""

    channel_id: str
    # Legacy whitelist. Lens now sends `excluded_source_ids` instead: the
    # channel filter is the scope, and Lens re-checks every hit against the
    # source's current state, so the request size no longer grows with the
    # number of sources (scale review S2).
    active_source_ids: list[str] | None = Field(default=None, max_length=500)
    excluded_source_ids: list[str] = Field(default_factory=list, max_length=500)
    max_sensitivity: Literal["PUBLIC", "PRIVATE"] = "PUBLIC"


class RetrieveBody(BaseModel):
    user_id: str
    community_id: str
    query: str = Field(min_length=1, max_length=1000)
    channel_ids: list[str] | None = Field(default=None, max_length=500)
    time_range: TimeRangeBody | None = None
    k: int = Field(default=8, ge=1, le=16)
    mode: Literal["lexical", "hybrid"] = "hybrid"
    lens: LensScope | None = None


class RebuildBody(BaseModel):
    community_id: str
    lexical: bool = False


async def _lens_hits(
    c: Container, body: RetrieveBody, community_id: str, ai_channels: frozenset[str]
) -> list[dict[str, Any]]:
    """Lens chunks (kind LENS) of one channel the user can read with AI on.
    Same ACL as messages: a channel outside `ai_channels` yields nothing."""
    if body.lens is None:
        return []
    channel_id = _uuid(body.lens.channel_id, "lens.channel_id")
    if channel_id not in ai_channels:
        return []
    active = body.lens.active_source_ids
    if active is not None and not active:
        return []
    sources = None if active is None else [_uuid(x, "lens.active_source_ids") for x in active]
    excluded = [_uuid(x, "lens.excluded_source_ids") for x in body.lens.excluded_source_ids]
    sens = ["PUBLIC"] if body.lens.max_sensitivity == "PUBLIC" else ["PUBLIC", "PRIVATE"]
    # GL-ADR-067: BM25 ‖ kNN fused with RRF; BM25 alone when the vector leg is unavailable.
    hits, _mode = await c.lens_retriever.retrieve(
        body.query,
        community_id=community_id,
        channel_id=channel_id,
        source_ids=sources,
        excluded_source_ids=excluded,
        sensitivities=sens,
        k=body.k,
    )
    return [
        {
            "id": f"L{i}",
            "kind": "LENS",
            "artifact_id": h.artifact_id,
            "artifact_version": h.artifact_version,
            "source_id": h.source_id,
            "source": h.source,
            "channel_id": h.channel_id,
            "title": h.title,
            "path": h.path,
            "commit": h.commit,
            "anchor": h.anchor,
            "sensitivity": h.sensitivity,
            "text": h.text,
            "score": h.score,
        }
        for i, h in enumerate(hits, start=1)
    ]


def create_app(build: Callable[[], Awaitable[Container]]) -> FastAPI:
    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        app.state.container = await build()
        try:
            yield
        finally:
            await app.state.container.aclose()

    app = FastAPI(
        title="GLITCH Search",
        version="1",
        lifespan=lifespan,
        docs_url=None,
        redoc_url=None,
        telemetry=FASTAPI_TELEMETRY_OFF,  # type: ignore[arg-type]
    )

    # Trace span, RED metrics and request/trace ids of every request (GL-ADR-061).
    app.add_middleware(ObservabilityMiddleware, service="search")
    mount_ops(app, "search")

    @app.exception_handler(ApiError)
    async def _api_error(_: Request, e: ApiError) -> JSONResponse:
        return JSONResponse({"error": e.code, "message": e.message}, status_code=e.status, headers=e.headers)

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

    @app.exception_handler(AuthorityUnavailable)
    async def _unavailable(_: Request, __: AuthorityUnavailable) -> JSONResponse:
        return JSONResponse({"error": "unavailable", "message": "a dependency is unavailable"}, status_code=503)

    @app.exception_handler(InvalidRequest)
    async def _invalid(_: Request, __: InvalidRequest) -> JSONResponse:
        return JSONResponse({"error": "invalid_input", "message": "invalid request"}, status_code=400)

    # ---- health ----------------------------------------------------------
    @app.get("/health/live")
    async def live() -> dict[str, str]:
        return {"status": "ok"}

    @app.get("/health/ready")
    async def ready(c: Annotated[Container, Depends(container)]) -> JSONResponse:
        checks = {"postgres": await c.store.ping(), "elasticsearch": await c.index.ping()}
        try:
            checks["redis"] = bool(await c.redis.ping())
        except Exception:
            checks["redis"] = False
        ok = all(checks.values())
        return JSONResponse({"status": "ok" if ok else "degraded", "checks": checks}, status_code=200 if ok else 503)

    # ---- public ----------------------------------------------------------
    @app.get("/v1/search")
    async def search(
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        q: Annotated[str, Query(min_length=1, max_length=256)],
        community_id: str,
        channel_id: str | None = None,
        author_id: str | None = None,
        from_: Annotated[str | None, Query(alias="from")] = None,
        to: str | None = None,
        has: Literal["attachment"] | None = None,
        cursor: Annotated[str | None, Query(max_length=512)] = None,
        limit: Annotated[int, Query(ge=1, le=50)] = 20,
    ) -> dict[str, Any]:
        await _limit(c, "search", user_id, SEARCH_LIMIT)
        inp = SearchInput(
            user_id=user_id,
            community_id=_uuid(community_id, "community_id"),
            q=q,
            channel_id=_uuid(channel_id, "channel_id") if channel_id else None,
            author_id=_uuid(author_id, "author_id") if author_id else None,
            time_from=from_,
            time_to=to,
            has_attachment=True if has == "attachment" else None,
            cursor=cursor,
            limit=limit,
        )
        try:
            return await c.search.run(inp)
        except InvalidQuery as e:
            raise ApiError(400, "invalid_input", str(e)) from e

    @app.post("/v1/ask")
    async def ask(
        body: AskBody, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> StreamingResponse:
        community_id = _uuid(body.community_id, "community_id")
        channel_ids = [_uuid(x, "channel_ids") for x in body.channel_ids] if body.channel_ids else None
        inp = AskInput(user_id=user_id, community_id=community_id, question=body.question, channel_ids=channel_ids)
        try:
            c.ask.validate(inp)
        except InvalidQuestion as e:
            raise ApiError(400, "invalid_input", str(e)) from e
        await _limit(c, "ask:user", user_id, ASK_USER_LIMIT)
        await _limit(c, "ask:community", community_id, ASK_COMMUNITY_LIMIT)
        ask_id = uuid7()
        await c.redis.set(f"ask:owner:{ask_id}", user_id, ex=OWNER_TTL_S)

        async def stream() -> AsyncIterator[bytes]:
            try:
                async for name, data in c.ask.run(inp, ask_id):
                    yield _sse(name, data)
            except AuthorityUnavailable:
                yield _sse("done", {"state": "FAILED", "reason": "DEPENDENCY_UNAVAILABLE", "fallback_hits": []})

        return StreamingResponse(
            stream(),
            media_type="text/event-stream",
            headers={"Cache-Control": "no-cache, no-transform", "X-Accel-Buffering": "no", "X-Ask-Id": ask_id},
        )

    @app.post("/v1/ask/{ask_id}/cancel", status_code=202)
    async def cancel(
        ask_id: str, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> dict[str, str]:
        ask_id = _uuid(ask_id, "ask_id")
        owner = await c.redis.get(f"ask:owner:{ask_id}")
        if owner != user_id:
            raise ApiError(404, "not_found", "ask not found")
        await c.ask.cancel(ask_id)
        return {"status": "cancelling"}

    @app.post("/v1/ask/{ask_id}/feedback", status_code=204)
    async def feedback(
        ask_id: str,
        body: FeedbackBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> None:
        if not await c.store.record_feedback(_uuid(ask_id, "ask_id"), user_id, body.rating, body.issue_type):
            raise ApiError(404, "not_found", "ask not found")

    # ---- internal --------------------------------------------------------
    @app.post("/internal/v1/retrieve", dependencies=[Depends(internal_key)])
    async def retrieve(body: RetrieveBody, c: Annotated[Container, Depends(container)]) -> dict[str, Any]:
        user_id = _uuid(body.user_id, "user_id")
        community_id = _uuid(body.community_id, "community_id")
        readable = await c.acl.readable(user_id, community_id)
        if not readable.ai_enabled:
            return {
                "evidence": [],
                "lens_evidence": [],
                "acl_policy_version": readable.policy_version,
                "ai_enabled": False,
            }
        channels = set(readable.ai_channel_ids)
        lens_hits = await _lens_hits(c, body, community_id, frozenset(readable.ai_channel_ids))
        if body.channel_ids:
            channels &= {_uuid(x, "channel_ids") for x in body.channel_ids}
        tr = None
        if body.time_range and body.time_range.from_ and body.time_range.to:
            tr = TimeRange(parse_time(body.time_range.from_), parse_time(body.time_range.to))
        res = await c.retriever.retrieve(
            user_id=user_id,
            community_id=community_id,
            query=body.query,
            channels=sorted(channels),
            time_range=tr,
            k=body.k,
            semantic=body.mode == "hybrid",
        )
        return {
            "evidence": [
                {
                    "id": e.ref,
                    "chunk_id": e.chunk_id,
                    "channel_id": e.channel_id,
                    "message_ids": list(e.message_ids),
                    "anchor_message_id": e.anchor_message_id,
                    "text": e.text,
                    "score": e.score,
                    "created_at": e.created_at,
                }
                for e in res.evidence
            ],
            "lens_evidence": lens_hits,
            "acl_policy_version": readable.policy_version,
            "ai_enabled": True,
        }

    @app.post("/internal/v1/index/rebuild", status_code=202, dependencies=[Depends(internal_key)])
    async def rebuild(body: RebuildBody, c: Annotated[Container, Depends(container)]) -> dict[str, int]:
        n = await schedule_backfill(
            c.store, c.community, _uuid(body.community_id, "community_id"), lexical=body.lexical
        )
        return {"channels": n}

    @app.get("/internal/metrics", dependencies=[Depends(internal_key)])
    async def metrics_endpoint() -> PlainTextResponse:
        return PlainTextResponse(generate_latest().decode(), media_type=CONTENT_TYPE_LATEST)

    return app
