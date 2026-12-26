"""HTTP adapter: token required, actor from the token only, error mapping."""

from __future__ import annotations

from collections.abc import Iterator, Mapping
from types import SimpleNamespace
from typing import Any

import pytest
from fastapi.testclient import TestClient

from glitch_ai.auth.verifier import Claims, InvalidToken, MissingToken
from glitch_ai.clients.identity import InactiveUser
from qa.adapters.http.app import create_app
from qa.application.service import QaService
from tests.unit.fakes import FakeBot, FakeCards, FakeCommunity, FakeLlm, FakeMessages, FakeRealtime, FakeStore, uid

GOOD = "Bearer good"
INACTIVE = "Bearer inactive"


class FakeVerifier:
    async def verify(self, header: str | None) -> Claims:
        if not header:
            raise MissingToken("missing")
        if header not in (GOOD, INACTIVE):
            raise InvalidToken("bad")
        sub = "inactive" if header == INACTIVE else "sub-1"
        return Claims(subject=sub, issuer="https://auth.glitch.local", client_id="glitch-web", token_use="access")

    async def aclose(self) -> None:
        return None


class FakeUsers:
    def __init__(self, user_id: str) -> None:
        self.user_id = user_id

    async def resolve(self, issuer: str, subject: str) -> Any:
        if subject == "inactive":
            raise InactiveUser("inactive")
        return SimpleNamespace(id=self.user_id)


class FakeRate:
    async def hit(self, *_: Any) -> Any:
        return SimpleNamespace(allowed=True, retry_after_ms=0)


@pytest.fixture
def ctx() -> Iterator[tuple[TestClient, FakeCommunity, str, str]]:
    user, community_id, channel = uid(), uid(), uid()
    store, community = FakeStore(), FakeCommunity(channel_community={channel: community_id})
    community.grant_read(user, channel)
    svc = QaService(
        store=store,  # type: ignore[arg-type]
        community=community,
        messages=FakeMessages(),
        bot=FakeBot(),
        realtime=FakeRealtime(),
        cards=FakeCards(),
        llm=FakeLlm(),
    )

    async def ping() -> bool:
        return True

    container = SimpleNamespace(
        verifier=FakeVerifier(),
        users=FakeUsers(user),
        service=svc,
        rate=FakeRate(),
        store=SimpleNamespace(ping=ping),
        card_index=SimpleNamespace(ping=ping),
        redis=SimpleNamespace(ping=ping),
        settings=SimpleNamespace(enabled=True),
    )

    async def build() -> Any:
        async def aclose() -> None:
            return None

        container.aclose = aclose
        return container

    with TestClient(create_app(build)) as c:
        yield c, community, channel, user


@pytest.mark.parametrize(
    ("headers", "status"),
    [({}, 401), ({"Authorization": "Bearer nope"}, 401), ({"Authorization": INACTIVE}, 403)],
)
def test_auth_negatives(
    ctx: tuple[TestClient, FakeCommunity, str, str], headers: Mapping[str, str], status: int
) -> None:
    c, _, channel, _ = ctx
    assert c.get(f"/v1/channels/{channel}/qa-config", headers=dict(headers)).status_code == status


def test_forward_headers_must_match_the_token(ctx: tuple[TestClient, FakeCommunity, str, str]) -> None:
    c, _, channel, _ = ctx
    r = c.get(
        f"/v1/channels/{channel}/qa-config",
        headers={"Authorization": GOOD, "X-Glitch-Subject": "someone-else"},
    )
    assert r.status_code == 401


def test_config_errors_map_to_status(ctx: tuple[TestClient, FakeCommunity, str, str]) -> None:
    c, community, channel, user = ctx
    h = {"Authorization": GOOD}
    assert c.get(f"/v1/channels/{uid()}/qa-config", headers=h).status_code == 404
    assert c.get(f"/v1/channels/{channel}/qa-config", headers=h).status_code == 403
    assert c.get("/v1/channels/not-a-uuid/qa-config", headers=h).status_code == 400
    community.perms[(user, channel)] = {"MANAGE_CHANNELS"}
    r = c.get(f"/v1/channels/{channel}/qa-config", headers=h)
    assert r.status_code == 200 and r.json()["mode"] == "OFF" and r.headers["ETag"] == '"0"'
    bad = c.put(f"/v1/channels/{channel}/qa-config", headers=h, json={"mode": "LOUD"})
    assert bad.status_code == 422


def test_patch_card_requires_if_match(ctx: tuple[TestClient, FakeCommunity, str, str]) -> None:
    c, _, _, _ = ctx
    r = c.patch(f"/v1/knowledge-cards/{uid()}", headers={"Authorization": GOOD}, json={"status": "ARCHIVED"})
    assert r.status_code == 428


def test_health(ctx: tuple[TestClient, FakeCommunity, str, str]) -> None:
    c, _, _, _ = ctx
    assert c.get("/health/live").json() == {"status": "ok"}
    assert c.get("/health/ready").status_code == 200


def test_my_suggestions_needs_a_readable_channel(ctx: tuple[TestClient, FakeCommunity, str, str]) -> None:
    c, _, channel, _ = ctx
    h = {"Authorization": GOOD}
    r = c.get(f"/v1/channels/{channel}/qa-suggestions/mine", headers=h)
    assert r.status_code == 200 and r.json() == {"items": []}
    assert c.get(f"/v1/channels/{uid()}/qa-suggestions/mine", headers=h).status_code == 404
    assert c.get(f"/v1/channels/{channel}/qa-suggestions/mine").status_code == 401
