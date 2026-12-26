"""HTTP adapter: verified actor, who may manage, versions, error mapping."""

from __future__ import annotations

from collections.abc import Iterator, Mapping
from types import SimpleNamespace
from typing import Any

import pytest
from fastapi.testclient import TestClient

from glitch_ai.auth.verifier import Claims, InvalidToken, MissingToken
from glitch_ai.clients.errors import AuthorityUnavailable
from glitch_ai.clients.identity import InactiveUser
from moderation.adapters.http.app import create_app
from moderation.application.cascade import Cascade
from moderation.application.service import Service
from tests.unit.fakes import FakeCommunity, FakeEmbedder, FakeJudge, FakeStore, ScriptedClassifier, uid

COMMUNITY = uid()
USERS = {"owner": uid(), "member": uid(), "stranger": uid()}
BODY = {"mode": "FLAG", "categories": ["spam", "threat"], "blocked_words": [" Mua  ACC "], "blocked_domains": []}


class FakeVerifier:
    async def verify(self, header: str | None) -> Claims:
        if not header:
            raise MissingToken("missing")
        sub = header.removeprefix("Bearer ")
        if sub not in (*USERS, "inactive"):
            raise InvalidToken("bad")
        return Claims(subject=sub, issuer="https://auth.glitch.local", client_id="glitch-web", token_use="access")


class FakeUsers:
    async def resolve(self, issuer: str, subject: str) -> Any:
        if subject == "inactive":
            raise InactiveUser("inactive")
        return SimpleNamespace(id=USERS[subject])


class FakeRate:
    allowed = True

    async def hit(self, *_: Any) -> Any:
        return SimpleNamespace(allowed=self.allowed, retry_after_ms=1500)


class Rig:
    def __init__(self, client: TestClient, community: FakeCommunity, store: FakeStore, rate: FakeRate) -> None:
        self.client, self.community, self.store, self.rate = client, community, store, rate

    def call(self, method: str, path: str = "", user: str = "owner", **kw: Any) -> Any:
        headers = {"Authorization": f"Bearer {user}", **kw.pop("headers", {})}
        return self.client.request(method, f"/v1/communities/{COMMUNITY}/moderation{path}", headers=headers, **kw)


@pytest.fixture
def rig() -> Iterator[Rig]:
    store, community, rate = FakeStore(), FakeCommunity(), FakeRate()
    community.managers.add(USERS["owner"])
    community.members.add(USERS["member"])
    cascade = Cascade(ScriptedClassifier(threat=0.97), FakeEmbedder(), FakeJudge())

    async def ping() -> bool:
        return True

    async def aclose() -> None:
        return None

    c = SimpleNamespace(
        verifier=FakeVerifier(),
        users=FakeUsers(),
        service=Service(store=store, community=community, cascade=cascade),  # type: ignore[arg-type]
        rate=rate,
        store=store,
        redis=SimpleNamespace(ping=ping),
        settings=SimpleNamespace(enabled=True, ai_enabled=True),
        aclose=aclose,
    )

    async def build() -> Any:
        return c

    with TestClient(create_app(build)) as client:
        yield Rig(client, community, store, rate)


@pytest.mark.parametrize(
    ("headers", "status"),
    [
        ({}, 401),
        ({"Authorization": "Bearer nope"}, 401),
        ({"Authorization": "Bearer inactive"}, 403),
        ({"Authorization": "Bearer owner", "X-Glitch-Subject": "someone-else"}, 401),
    ],
)
def test_auth_negatives(rig: Rig, headers: Mapping[str, str], status: int) -> None:
    for method, path in (("GET", ""), ("PUT", ""), ("GET", "/findings"), ("POST", "/try")):
        url = f"/v1/communities/{COMMUNITY}/moderation{path}"
        body = {"text": "x"} if method == "POST" else BODY
        r = rig.client.request(method, url, headers=dict(headers), json=None if method == "GET" else body)
        assert r.status_code == status, (method, path)


def test_only_managers(rig: Rig) -> None:
    for user, status in (("member", 403), ("stranger", 404)):
        assert rig.call("GET", user=user).status_code == status
        assert rig.call("PUT", user=user, json=BODY, headers={"If-Match": '"0"'}).status_code == status
        assert rig.call("GET", "/findings", user=user).status_code == status
        assert rig.call("POST", "/try", user=user, json={"text": "x"}).status_code == status
    assert rig.store.saved == {}


def test_settings_round_trip_with_versions(rig: Rig) -> None:
    r = rig.call("GET")
    assert r.status_code == 200 and r.json()["mode"] == "OFF" and r.headers["ETag"] == '"0"'
    assert rig.call("PUT", json=BODY).status_code == 428
    r = rig.call("PUT", json=BODY, headers={"If-Match": '"0"'})
    assert r.status_code == 200 and r.headers["ETag"] == '"1"'
    assert r.json()["blocked_words"] == ["mua acc"] and r.json()["categories"] == ["spam", "threat"]
    assert rig.call("PUT", json=BODY, headers={"If-Match": '"0"'}).status_code == 412


@pytest.mark.parametrize(
    "change",
    [
        {"mode": "BAN"},
        {"categories": ["hate"]},
        {"blocked_words": ["x"]},
        {"blocked_words": [f"từ {n}" for n in range(201)]},
        {"blocked_domains": ["not a domain"]},
    ],
)
def test_invalid_settings(rig: Rig, change: dict[str, Any]) -> None:
    r = rig.call("PUT", json={**BODY, **change}, headers={"If-Match": "0"})
    assert r.status_code == 400 and r.json()["error"] == "invalid_input"


def test_domains_are_cleaned(rig: Rig) -> None:
    body = {**BODY, "blocked_domains": ["https://Bad.Example/path", "*.bad.example"]}
    r = rig.call("PUT", json=body, headers={"If-Match": "0"})
    assert r.json()["blocked_domains"] == ["bad.example"]


def test_findings_page(rig: Rig) -> None:
    r = rig.call("GET", "/findings?limit=2").json()
    assert len(r["items"]) == 2
    assert rig.call("GET", "/findings", params={"limit": 2, "cursor": r["next_cursor"]}).status_code == 200
    assert rig.call("GET", "/findings", params={"cursor": "junk"}).status_code == 400


def test_try_stores_nothing(rig: Rig) -> None:
    r = rig.call("POST", "/try", json={"text": "thử một câu"})
    assert r.json()["finding"] == {"stage": "CLASSIFIER", "category": "threat", "score": 0.97, "action": "FLAG"}
    assert rig.store.found == []
    rig.rate.allowed = False
    r = rig.call("POST", "/try", json={"text": "x"})
    assert r.status_code == 429 and r.headers["Retry-After"] == "2"


def test_fails_closed_without_community(rig: Rig) -> None:
    rig.community.error = AuthorityUnavailable("down")
    assert rig.call("GET").status_code == 503


def test_health(rig: Rig) -> None:
    assert rig.client.get("/health/live").status_code == 200
    assert rig.client.get("/health/ready").json()["ai_enabled"] is True
