"""HTTP adapter: auth negatives, internal key, IDOR on ask ids, rate limit, SSE shape."""

from __future__ import annotations

import json
from dataclasses import dataclass, field
from types import SimpleNamespace
from typing import Any

import fakeredis.aioredis
import pytest
from fastapi.testclient import TestClient

from glitch_ai.auth.verifier import AuthUnavailable, Claims, InvalidToken, MissingToken
from glitch_ai.clients.identity import InactiveUser, ResolvedUser
from glitch_ai.guard.budget import BudgetGuard
from glitch_ai.guard.ratelimit import RateLimiter
from glitch_ai.providers.registry import ProviderRegistry, RegistryConfig
from search.adapters.http.app import create_app
from search.application.acl import Acl
from search.application.ask import AskService
from search.application.retrieval import Retriever
from search.application.search_messages import SearchMessages

from .fakes import FakeCommunity, FakeIndex, FakeMessages, FakeStore

ISS = "https://cognito-idp.example/pool"
C = "00000000-0000-7000-8000-00000000c001"
KEY = "k" * 40
USERS = {"alice": "00000000-0000-7000-8000-0000000000a1", "bob": "00000000-0000-7000-8000-0000000000b2"}


class FakeVerifier:
    async def verify(self, authorization: str | None) -> Claims:
        token = (authorization or "").removeprefix("Bearer ").strip()
        if not token:
            raise MissingToken("missing")
        if token == "jwks-down":
            raise AuthUnavailable("down")
        if token.startswith("id:") or token not in (*USERS, "inactive"):
            raise InvalidToken("bad")
        return Claims(subject=token, issuer=ISS, client_id="web", token_use="access")

    async def aclose(self) -> None: ...


class FakeUsers:
    async def resolve(self, issuer: str, subject: str) -> ResolvedUser:
        if subject == "inactive":
            raise InactiveUser("inactive")
        return ResolvedUser(id=USERS[subject], status="ACTIVE")


@dataclass
class Feedback:
    rows: dict[tuple[str, str], int] = field(default_factory=dict)


@pytest.fixture
def client() -> TestClient:
    redis = fakeredis.aioredis.FakeRedis(decode_responses=True)
    community = FakeCommunity(readable={USERS["alice"]: {"chan-open"}, USERS["bob"]: set()})
    messages = FakeMessages()
    messages.add("m1", "chan-open", 1, "deadline thứ Sáu")
    index = FakeIndex(messages)
    acl = Acl(community, redis)
    registry = ProviderRegistry(
        RegistryConfig.from_mapping({"profiles": {"search.ask.answer": {"chain": ["fake:llm"], "timeout_s": 2}}}),
        allow_paid=False,
    )
    registry.chat("search.ask.answer")
    llm = registry.fake("fake:llm")
    llm.responder = lambda _r: "Thứ Sáu [E1]."  # type: ignore[union-attr]
    store = FakeStore()

    async def record_feedback(query_id: str, user_id: str, rating: int, issue: str | None) -> bool:
        return any(a.id == query_id and a.user_id == user_id for a in store.audits)

    store.record_feedback = record_feedback  # type: ignore[attr-defined]
    retriever = Retriever(index, acl, messages, redis, None)  # type: ignore[arg-type]
    container = SimpleNamespace(
        settings=SimpleNamespace(internal_key=KEY),
        redis=redis,
        verifier=FakeVerifier(),
        users=FakeUsers(),
        acl=acl,
        retriever=retriever,
        store=store,
        community=community,
        index=SimpleNamespace(ping=_true),
        search=SearchMessages(index, acl, messages),  # type: ignore[arg-type]
        ask=AskService(
            acl=acl,
            retriever=retriever,
            registry=registry,
            store=store,  # type: ignore[arg-type]
            redis=redis,
            budget=BudgetGuard(redis, 0),
            timezone="UTC",
        ),
        rate=RateLimiter(redis, "t"),
        aclose=_noop,
    )

    async def build() -> Any:
        return container

    with TestClient(create_app(build)) as c:
        yield c


async def _true() -> bool:
    return True


async def _noop() -> None:
    return None


def _auth(user: str) -> dict[str, str]:
    return {"Authorization": f"Bearer {user}"}


def _sse(text: str) -> list[tuple[str, dict[str, Any]]]:
    out = []
    for block in text.strip().split("\n\n"):
        lines = dict(line.split(": ", 1) for line in block.splitlines())
        out.append((lines["event"], json.loads(lines["data"])))
    return out


@pytest.mark.parametrize(
    ("headers", "status"),
    [
        ({}, 401),
        (_auth("id:alice"), 401),
        (_auth("nobody"), 401),
        (_auth("jwks-down"), 503),
        (_auth("inactive"), 403),
        ({**_auth("alice"), "X-Glitch-Subject": "bob"}, 401),
    ],
)
def test_auth_negatives(client: TestClient, headers: dict[str, str], status: int) -> None:
    r = client.get("/v1/search", params={"q": "deadline", "community_id": C}, headers=headers)
    assert r.status_code == status


def test_search_respects_acl(client: TestClient) -> None:
    r = client.get("/v1/search", params={"q": "deadline", "community_id": C}, headers=_auth("alice"))
    assert r.status_code == 200 and r.json()["items"][0]["message_id"] == "m1"
    r = client.get("/v1/search", params={"q": "deadline", "community_id": C}, headers=_auth("bob"))
    assert r.json()["items"] == []
    r = client.get("/v1/search", params={"q": "deadline", "community_id": "nope"}, headers=_auth("alice"))
    assert r.status_code == 400


def test_search_rate_limited(client: TestClient) -> None:
    codes = [
        client.get("/v1/search", params={"q": "x", "community_id": C}, headers=_auth("alice")).status_code
        for _ in range(35)
    ]
    assert 429 in codes


def test_ask_streams_sse_and_feedback_is_owner_only(client: TestClient) -> None:
    r = client.post("/v1/ask", json={"community_id": C, "question": "deadline khi nào"}, headers=_auth("alice"))
    assert r.status_code == 200 and r.headers["content-type"].startswith("text/event-stream")
    events = _sse(r.text)
    assert next(e for e, _ in events) == "meta" and events[-1][1]["state"] == "ANSWERED"
    ask_id = events[0][1]["ask_id"]
    assert client.post(f"/v1/ask/{ask_id}/feedback", json={"rating": 1}, headers=_auth("alice")).status_code == 204
    assert client.post(f"/v1/ask/{ask_id}/feedback", json={"rating": 1}, headers=_auth("bob")).status_code == 404
    assert client.post(f"/v1/ask/{ask_id}/cancel", headers=_auth("bob")).status_code == 404
    assert client.post(f"/v1/ask/{ask_id}/cancel", headers=_auth("alice")).status_code == 202


def test_ask_validation(client: TestClient) -> None:
    assert client.post("/v1/ask", json={"community_id": C, "question": ""}, headers=_auth("alice")).status_code == 422
    assert (
        client.post("/v1/ask", json={"community_id": "x", "question": "q"}, headers=_auth("alice")).status_code == 400
    )


def test_internal_routes_need_key(client: TestClient) -> None:
    body = {"user_id": USERS["alice"], "community_id": C, "query": "deadline"}
    assert client.post("/internal/v1/retrieve", json=body).status_code == 401
    assert (
        client.post("/internal/v1/retrieve", json=body, headers={"X-Glitch-Internal-Key": "wrong"}).status_code == 401
    )
    r = client.post("/internal/v1/retrieve", json=body, headers={"X-Glitch-Internal-Key": KEY})
    assert r.status_code == 200 and r.json()["evidence"][0]["message_ids"] == ["m1"]
    bob = {**body, "user_id": USERS["bob"]}
    assert (
        client.post("/internal/v1/retrieve", json=bob, headers={"X-Glitch-Internal-Key": KEY}).json()["evidence"] == []
    )


def test_health(client: TestClient) -> None:
    assert client.get("/health/live").json() == {"status": "ok"}
