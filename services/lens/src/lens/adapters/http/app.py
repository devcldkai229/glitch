"""HTTP adapter (contracts/lens-api.md). Routes sit behind the BFF and
re-verify the Identity access token themselves; the actor is always the
verified user. Questions, answers and file text are never logged.
"""

from __future__ import annotations

import hashlib
import hmac
import json
import uuid
from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import asynccontextmanager
from typing import Annotated, Any, Literal

from fastapi import Depends, FastAPI, Header, Query, Request
from fastapi.responses import JSONResponse, Response, StreamingResponse
from pydantic import BaseModel, Field

from glitch_ai.asgi import FASTAPI_TELEMETRY_OFF, ObservabilityMiddleware
from glitch_ai.auth.verifier import AuthError, check_forward_headers
from glitch_ai.clients.errors import AuthorityUnavailable, InvalidRequest
from glitch_ai.clients.http import NotFound, Unavailable
from glitch_ai.clients.identity import InactiveUser
from glitch_ai.guard.budget import WorkloadBudgetExceeded
from glitch_ai.guard.ratelimit import Limit
from glitch_ai.ops import mount_ops
from lens.adapters.outbound.web import UrlRejected, content_length
from lens.adapters.postgres.store import NotFoundError, VersionConflict
from lens.application.github_connect import (
    AppNotInstalled,
    GithubPermission,
    GithubUnconfigured,
    InvalidState,
    PrivateRepoPublicChannel,
)
from lens.application.service import (
    AiDisabled,
    AlreadyBound,
    BindingLimit,
    ConsentOutdated,
    ConsentRequired,
    Forbidden,
    InvalidInput,
    LensOff,
)
from lens.container import Container
from lens.metrics import metrics

WRITE_LIMIT = Limit(capacity=30, per_second=0.5)
WEBHOOK_MAX_BYTES = 1024 * 1024
ASK_LIMIT = Limit(capacity=10, per_second=1 / 6)  # #11: ten asks a minute per user
SYNC_LIMIT = Limit(capacity=1, per_second=1 / 300)  # #10: one manual sync per 5 minutes per binding

_ERRORS: tuple[tuple[type[Exception], int, str, str], ...] = (
    (NotFoundError, 404, "not_found", "not found"),
    (NotFound, 404, "not_found", "not found"),
    (Forbidden, 403, "forbidden", "you cannot manage Lens in this channel"),
    (AiDisabled, 403, "ai_disabled", "AI features are turned off for this community or channel"),
    (ConsentOutdated, 400, "consent_outdated", "the consent text changed, show it again"),
    (InvalidInput, 400, "invalid_input", "invalid request"),
    (GithubPermission, 403, "github_permission", "you cannot share this repo (private needs admin or maintain)"),
    (
        PrivateRepoPublicChannel,
        409,
        "private_repo_public_channel",
        "a private repo cannot be bound to a channel guests can read",
    ),
    (AppNotInstalled, 409, "app_not_installed", "install the GLITCH Lens GitHub App on this repo first"),
    (AlreadyBound, 409, "already_bound", "this resource is already connected to the channel"),
    (BindingLimit, 409, "binding_limit", "this channel has the maximum number of bindings of this kind"),
    (LensOff, 409, "lens_disabled", "turn Lens on for this channel first"),
    (ConsentRequired, 422, "consent_required", "confirm who will be able to ask about this resource"),
    (InvalidState, 400, "invalid_state", "the GitHub authorization expired or does not belong to you, start again"),
    (GithubUnconfigured, 503, "github_unconfigured", "GitHub is not configured on this server"),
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


class CallbackBody(BaseModel):
    code: str = Field(min_length=1, max_length=200)
    state: str = Field(min_length=1, max_length=200)


class BindingBody(BaseModel):
    pick_token: str = Field(min_length=1, max_length=200)
    repo_id: int = Field(ge=1)
    branch: str = Field(min_length=1, max_length=200)
    path_globs: list[str] = Field(default_factory=list, max_length=10)
    consent: bool = False


class AskBody(BaseModel):
    question: str = Field(min_length=1, max_length=2000)
    image_asset_id: str | None = None


class FeedbackBody(BaseModel):
    rating: Literal[1, -1]
    reason: Literal["INACCURATE", "MISSING_SOURCE", "NOT_USEFUL", "WRONG_CITATION"] | None = None


def _sse(event: str, data: dict[str, Any]) -> bytes:
    body = json.dumps(data, ensure_ascii=False, separators=(",", ":"))
    return f"event: {event}\ndata: {body}\n\n".encode()


class UrlBody(BaseModel):
    url: str = Field(min_length=1, max_length=2048)
    consent: bool = False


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
    mount_ops(app, "lens", lens_audit=True)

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

    @app.exception_handler(UrlRejected)
    async def _url_rejected(_: Request, e: UrlRejected) -> JSONResponse:
        return JSONResponse(
            {
                "error": "url_rejected",
                "reason": e.code,
                "message": "this URL cannot be added (https public pages only)",
            },
            status_code=422,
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

    # ---- #14 audit trail ---------------------------------------------------------
    @app.get("/v1/channels/{channel_id}/lens/audit")
    async def audit(
        channel_id: str,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
        cursor: Annotated[str | None, Query()] = None,
        limit: Annotated[int, Query(ge=1, le=100)] = 50,
    ) -> JSONResponse:
        before = _uuid(cursor, "cursor") if cursor else None
        body = await c.service.audit(user_id, _uuid(channel_id, "channel_id"), before, limit)
        return JSONResponse(body, headers={"Cache-Control": "no-store"})

    # ---- #4-#7 GitHub connect (C1) ---------------------------------------------
    @app.post("/v1/channels/{channel_id}/lens/github/start")
    async def github_start(
        channel_id: str,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> JSONResponse:
        await _limit(c, "github", user_id)
        url = await c.connect.start(user_id, _uuid(channel_id, "channel_id"))
        return JSONResponse({"authorize_url": url}, headers={"Cache-Control": "no-store"})

    @app.post("/v1/github/callback")
    async def github_callback(
        body: CallbackBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> JSONResponse:
        await _limit(c, "github", user_id)
        out = await c.connect.callback(user_id, body.code, body.state)
        metrics.github_connects.labels("authorized").inc()
        return JSONResponse(out, headers={"Cache-Control": "no-store"})

    @app.get("/v1/github/pick/{token}/repos")
    async def github_repos(
        token: str,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> JSONResponse:
        return JSONResponse(await c.connect.repos(user_id, token), headers={"Cache-Control": "no-store"})

    @app.post("/v1/channels/{channel_id}/lens/bindings", status_code=201)
    async def github_bind(
        channel_id: str,
        body: BindingBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> dict[str, Any]:
        await _limit(c, "github", user_id)
        src = await c.connect.bind(
            user_id,
            _uuid(channel_id, "channel_id"),
            pick_token=body.pick_token,
            repo_id=body.repo_id,
            branch=body.branch,
            path_globs=body.path_globs,
            consent=body.consent,
        )
        metrics.github_connects.labels("bound").inc()
        return src.to_json()

    # ---- #8 public URL (C3) / #10 sync now ------------------------------------------
    @app.post("/v1/channels/{channel_id}/lens/urls", status_code=201)
    async def add_url(
        channel_id: str,
        body: UrlBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> dict[str, Any]:
        await _limit(c, "url", user_id)
        src = await c.urls.add(user_id, _uuid(channel_id, "channel_id"), url=body.url, consent=body.consent)
        return src.to_json()

    @app.post("/v1/lens/bindings/{binding_id}/sync", status_code=202)
    async def sync_now(
        binding_id: str,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> Response:
        bid = _uuid(binding_id, "binding_id")

        async def gate() -> None:  # after authorization, so strangers cannot spend the binding's limit
            await _limit(c, "sync", bid, SYNC_LIMIT)

        await c.service.sync_now(user_id, bid, gate)
        return Response(status_code=202)

    # ---- #11 Quick Ask / #12 feedback (D1) -------------------------------------------
    @app.post("/v1/channels/{channel_id}/lens/ask", response_model=None)
    async def ask(
        channel_id: str,
        body: AskBody,
        request: Request,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> StreamingResponse | JSONResponse:
        if body.image_asset_id:
            raise ApiError(400, "image_not_supported", "images in questions are not supported yet")
        await _limit(c, "ask", user_id, ASK_LIMIT)
        prepared = await c.ask.prepare(user_id, _uuid(channel_id, "channel_id"), body.question)
        headers = {"Cache-Control": "no-cache, no-transform", "X-Accel-Buffering": "no", "X-Ask-Id": prepared.ask_id}
        if "text/event-stream" in (request.headers.get("accept") or ""):

            async def events() -> AsyncIterator[bytes]:
                async for event, data in c.ask.stream(prepared):
                    yield _sse(event, data)

            return StreamingResponse(events(), media_type="text/event-stream", headers=headers)
        final: dict[str, Any] | None = None
        async for event, data in c.ask.stream(prepared):
            if event == "done":
                final = data
            elif event == "error":
                return JSONResponse({"error": "unavailable", "message": "the model is unavailable"}, 503)
        return JSONResponse(final or {}, headers={"Cache-Control": "no-store", "X-Ask-Id": prepared.ask_id})

    @app.post("/v1/lens/asks/{ask_id}/feedback", status_code=204)
    async def feedback(
        ask_id: str,
        body: FeedbackBody,
        c: Annotated[Container, Depends(container)],
        user_id: Annotated[str, Depends(principal)],
    ) -> Response:
        if not await c.ask.feedback(user_id, _uuid(ask_id, "ask_id"), body.rating, body.reason):
            raise ApiError(404, "not_found", "not found")  # another user's ask looks like a missing one
        return Response(status_code=204)

    # ---- #13 GitHub webhook (optional, production) -------------------------------
    @app.post("/v1/github/webhook", status_code=204)
    async def github_webhook(request: Request, c: Annotated[Container, Depends(container)]) -> Response:
        """Only schedules a sync; the payload never reaches the index. Unknown
        or unsigned deliveries are refused; no secret configured = not mounted."""
        secret = c.settings.github.webhook_secret
        if not secret:
            raise ApiError(404, "not_found", "not found")
        try:
            declared = content_length(dict(request.headers))
        except ValueError as e:
            raise ApiError(400, "invalid_input", "bad Content-Length") from e
        if declared is not None and declared > WEBHOOK_MAX_BYTES:
            raise ApiError(413, "too_large", "payload too large")
        raw = await request.body()
        if len(raw) > WEBHOOK_MAX_BYTES:
            raise ApiError(413, "too_large", "payload too large")
        want = "sha256=" + hmac.new(secret.encode(), raw, hashlib.sha256).hexdigest()
        got = request.headers.get("x-hub-signature-256") or ""
        if not hmac.compare_digest(got.encode(), want.encode()):
            raise ApiError(401, "unauthorized", "invalid signature")
        event = request.headers.get("x-github-event") or ""
        try:
            p = json.loads(raw)
        except ValueError as e:
            raise ApiError(400, "invalid_input", "invalid JSON") from e
        n = 0
        if event == "push" and str(p.get("ref", "")).startswith("refs/heads/"):
            repo_id = int((p.get("repository") or {}).get("id") or 0)
            if repo_id:
                n = await c.store.schedule_github(repo_ids=[repo_id], branch=p["ref"].removeprefix("refs/heads/"))
        elif event == "installation":
            iid = int((p.get("installation") or {}).get("id") or 0)
            if iid:
                n = await c.store.schedule_github(installation_id=iid)
        elif event == "installation_repositories":
            iid = int((p.get("installation") or {}).get("id") or 0)
            ids = [int(r["id"]) for r in p.get("repositories_removed") or [] if r.get("id")]
            if iid and ids:
                n = await c.store.schedule_github(repo_ids=ids, installation_id=iid)
        metrics.github_webhooks.labels(
            event if event in ("push", "installation", "installation_repositories", "ping") else "other"
        ).inc()
        if n:
            metrics.github_connects.labels("webhook_scheduled").inc()
        return Response(status_code=204)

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
