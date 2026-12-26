"""HTTP adapter (contracts/qa-api.md). Routes sit behind the BFF and re-verify
the Identity access token themselves; the actor is always the verified user.
Question and answer text is never logged.
"""

from __future__ import annotations

import uuid
from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import asynccontextmanager
from datetime import datetime
from typing import Annotated, Any, Literal

from fastapi import Depends, FastAPI, Header, Query, Request
from fastapi.responses import JSONResponse, Response
from pydantic import BaseModel, Field

from glitch_ai.asgi import FASTAPI_TELEMETRY_OFF, ObservabilityMiddleware
from glitch_ai.auth.verifier import AuthError, check_forward_headers
from glitch_ai.clients.errors import AuthorityUnavailable, InvalidRequest
from glitch_ai.clients.http import NotFound, Unavailable
from glitch_ai.clients.identity import InactiveUser
from glitch_ai.guard.ratelimit import Limit
from glitch_ai.ops import mount_ops
from qa.adapters.postgres.store import VersionConflict
from qa.application.service import AiDisabled, Forbidden, InvalidInput, InvalidState, NotFoundError, NotPublicSafe
from qa.container import Container

WRITE_LIMIT = Limit(capacity=30, per_second=0.5)

_ERRORS: tuple[tuple[type[Exception], int, str, str], ...] = (
    (NotFoundError, 404, "not_found", "not found"),
    (NotFound, 404, "not_found", "not found"),
    (Forbidden, 403, "forbidden", "not allowed"),
    (AiDisabled, 409, "ai_disabled", "AI features are turned off for this community or channel"),
    (InvalidInput, 400, "invalid_input", "invalid request"),
    (InvalidState, 409, "invalid_state", "not possible in the current state"),
    (NotPublicSafe, 409, "not_public_safe", "this answer uses sources from other channels and cannot be posted"),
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


async def _limit(c: Container, scope: str, key: str) -> None:
    try:
        d = await c.rate.hit(scope, key, WRITE_LIMIT)
    except Exception:
        return  # Redis down: the limiter alone does not fail requests
    if not d.allowed:
        raise ApiError(
            429, "rate_limited", "too many requests", {"Retry-After": str(max(1, (d.retry_after_ms + 999) // 1000))}
        )


def _versioned(body: dict[str, Any], version: int, status: int = 200) -> JSONResponse:
    return JSONResponse(body, status_code=status, headers={"ETag": f'"{version}"'})


class ConfigBody(BaseModel):
    mode: Literal["OFF", "SUGGEST", "PUBLIC_REPLY"]
    min_confidence: float = Field(default=0.7, ge=0.3, le=0.99)
    public_delay_s: int = Field(default=120, ge=0, le=3600)


class FeedbackBody(BaseModel):
    verdict: Literal["HELPFUL", "NOT_HELPFUL", "WRONG"]


class ResolveBody(BaseModel):
    answer_message_ids: list[str] = Field(default_factory=list, max_length=20)


class CardPatch(BaseModel):
    title: str | None = Field(default=None, max_length=200)
    answer_md: str | None = Field(default=None, max_length=4000)
    tags: list[str] | None = Field(default=None, max_length=8)
    status: Literal["DRAFT", "PUBLISHED", "ARCHIVED"] | None = None


def create_app(build: Callable[[], Awaitable[Container]]) -> FastAPI:
    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        app.state.container = await build()
        try:
            yield
        finally:
            await app.state.container.aclose()

    app = FastAPI(
        title="GLITCH Q&A",
        version="1",
        lifespan=lifespan,
        docs_url=None,
        redoc_url=None,
        telemetry=FASTAPI_TELEMETRY_OFF,  # type: ignore[arg-type]
    )
    app.add_middleware(ObservabilityMiddleware, service="qa")
    mount_ops(app, "qa")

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
        checks = {"postgres": await c.store.ping(), "elasticsearch": await c.card_index.ping()}
        try:
            checks["redis"] = bool(await c.redis.ping())
        except Exception:
            checks["redis"] = False
        ok = checks["postgres"] and checks["redis"]  # cards degrade to "no cards" without ES
        return JSONResponse(
            {"status": "ok" if ok else "degraded", "checks": checks, "enabled": c.settings.enabled},
            status_code=200 if ok else 503,
        )

    # ---- #1 / #2 channel config ---------------------------------------------------
    @app.get("/v1/channels/{channel_id}/qa-config")
    async def get_config(
        channel_id: str, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> JSONResponse:
        view = await c.service.get_config(user_id, _uuid(channel_id, "channel_id"))
        body = view.to_json()
        return _versioned(body, int(body["version"]))

    @app.put("/v1/channels/{channel_id}/qa-config")
    async def put_config(
        channel_id: str,
        body: ConfigBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        if_match: Annotated[str | None, Header()] = None,
    ) -> JSONResponse:
        await _limit(c, "config", user_id)
        cfg = await c.service.put_config(
            user_id,
            _uuid(channel_id, "channel_id"),
            mode=body.mode,
            min_confidence=body.min_confidence,
            public_delay_s=body.public_delay_s,
            if_match=_if_match(if_match, required=False),
        )
        return _versioned(cfg.to_json(), cfg.version)

    # ---- #3 suggestion of a question (asker; channel readers once public) ----------
    @app.get("/v1/messages/{message_id}/qa-suggestion")
    async def get_suggestion(
        message_id: str, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> dict[str, Any]:
        s = await c.service.suggestion_for_message(user_id, _uuid(message_id, "message_id"))
        return {**s.to_json(), "is_asker": s.asker_id == user_id}

    # ---- #3b the caller's private cards in a channel (after a reload) ---------------
    @app.get("/v1/channels/{channel_id}/qa-suggestions/mine")
    async def my_suggestions(
        channel_id: str, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> dict[str, Any]:
        items = await c.service.private_suggestions(user_id, _uuid(channel_id, "channel_id"))
        return {"items": [{**s.to_json(), "is_asker": True} for s in items]}

    # ---- #4..#6 suggestion actions ------------------------------------------------
    @app.post("/v1/suggestions/{suggestion_id}/feedback", status_code=204)
    async def feedback(
        suggestion_id: str,
        body: FeedbackBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> Response:
        await _limit(c, "feedback", user_id)
        await c.service.feedback(user_id, _uuid(suggestion_id, "suggestion_id"), body.verdict)
        return Response(status_code=204)

    @app.post("/v1/suggestions/{suggestion_id}/promote")
    async def promote(
        suggestion_id: str, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> dict[str, Any]:
        await _limit(c, "promote", user_id)
        return (await c.service.promote(user_id, _uuid(suggestion_id, "suggestion_id"))).to_json()

    @app.post("/v1/suggestions/{suggestion_id}/retract")
    async def retract(
        suggestion_id: str, c: Annotated[Container, Depends(container)], user_id: Annotated[str, Depends(principal)]
    ) -> dict[str, Any]:
        await _limit(c, "retract", user_id)
        return (await c.service.retract(user_id, _uuid(suggestion_id, "suggestion_id"))).to_json()

    # ---- #7 resolve ----------------------------------------------------------------
    @app.post("/v1/questions/{message_id}/resolve", status_code=202)
    async def resolve(
        message_id: str,
        body: ResolveBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> dict[str, Any]:
        await _limit(c, "resolve", user_id)
        queued = await c.service.resolve(
            user_id,
            _uuid(message_id, "message_id"),
            [_uuid(a, "answer_message_ids") for a in body.answer_message_ids],
        )
        return {"message_id": message_id, "curation_queued": queued}

    # ---- #8 / #9 knowledge cards -----------------------------------------------------
    @app.get("/v1/communities/{community_id}/knowledge-cards")
    async def list_cards(
        community_id: str,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        status: Annotated[str | None, Query(max_length=20)] = None,
        q: Annotated[str | None, Query(max_length=100)] = None,
        cursor: Annotated[str | None, Query(max_length=200)] = None,
        limit: Annotated[int, Query(ge=1, le=50)] = 20,
    ) -> dict[str, Any]:
        page = await c.service.list_cards(
            user_id, _uuid(community_id, "community_id"), status=status, query=q, cursor=cursor, limit=limit
        )
        return {"items": [x.to_json() for x in page.items], "next_cursor": page.next_cursor}

    @app.patch("/v1/knowledge-cards/{card_id}")
    async def patch_card(
        card_id: str,
        body: CardPatch,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        if_match: Annotated[str | None, Header()] = None,
    ) -> JSONResponse:
        await _limit(c, "card", user_id)
        version = _if_match(if_match, required=True)
        assert version is not None  # noqa: S101 - required=True raises otherwise
        card = await c.service.patch_card(
            user_id,
            _uuid(card_id, "card_id"),
            if_match=version,
            title=body.title,
            answer_md=body.answer_md,
            tags=body.tags,
            status=body.status,
        )
        return _versioned(card.to_json(), card.version)

    # ---- #10 stats ---------------------------------------------------------------------
    @app.get("/v1/communities/{community_id}/qa-stats")
    async def stats(
        community_id: str,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        from_: Annotated[datetime | None, Query(alias="from")] = None,
        to: Annotated[datetime | None, Query()] = None,
    ) -> dict[str, Any]:
        s = await c.service.stats(user_id, _uuid(community_id, "community_id"), from_, to)
        return s.to_json()

    return app
