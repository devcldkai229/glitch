"""HTTP adapter: token required, actor from the token only, SSE, error mapping."""

from __future__ import annotations

from collections.abc import Iterator, Mapping
from types import SimpleNamespace
from typing import Any

import pytest
from fastapi.testclient import TestClient

from catchup.adapters.http.app import create_app
from catchup.application.service import CatchupService
from catchup.application.summarizer import Summarizer
from glitch_ai.auth.verifier import Claims, InvalidToken, MissingToken
from glitch_ai.clients.identity import InactiveUser
from tests.unit.fakes import FakeCommunity, FakeCursors, FakeLlm, FakeMessages, FakeStore, msg, uid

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
def ctx() -> Iterator[tuple[TestClient, str, str]]:
    user, cid, ch = uid(), uid(), uid()
    store, messages, llm = FakeStore(), FakeMessages(), FakeLlm()
    for seq in range(1, 61):
        messages.add(msg(ch, seq, f"message {seq}"))
    community = FakeCommunity(readable={(user, cid): {ch}}, channels={cid: [ch]})
    summarizer = Summarizer(store=store, messages=messages, llm=llm)  # type: ignore[arg-type]
    svc = CatchupService(
        store=store,  # type: ignore[arg-type]
        community=community,
        messages=messages,
        cursors=FakeCursors(messages),
        llm=llm,
        summarizer=summarizer,
    )

    async def ping() -> bool:
        return True

    c = SimpleNamespace(
        verifier=FakeVerifier(),
        users=FakeUsers(user),
        service=svc,
        rate=FakeRate(),
        store=SimpleNamespace(ping=ping),
        redis=SimpleNamespace(ping=ping),
        settings=SimpleNamespace(enabled=True),
    )

    async def build() -> Any:
        async def aclose() -> None:
            return None

        c.aclose = aclose
        return c

    with TestClient(create_app(build)) as client:
        yield client, cid, user


@pytest.mark.parametrize(
    ("headers", "status"),
    [({}, 401), ({"Authorization": "Bearer nope"}, 401), ({"Authorization": INACTIVE}, 403)],
)
def test_auth_negatives(ctx: tuple[TestClient, str, str], headers: Mapping[str, str], status: int) -> None:
    c, cid, _ = ctx
    assert c.get(f"/v1/communities/{cid}/catchup", headers=dict(headers)).status_code == status
    assert c.get("/v1/me/catchup-settings", headers=dict(headers)).status_code == status


def test_forward_headers_must_match_the_token(ctx: tuple[TestClient, str, str]) -> None:
    c, cid, _ = ctx
    r = c.get(f"/v1/communities/{cid}/catchup", headers={"Authorization": GOOD, "X-Glitch-Subject": "someone-else"})
    assert r.status_code == 401


def test_catchup_json_and_errors(ctx: tuple[TestClient, str, str]) -> None:
    c, cid, _ = ctx
    h = {"Authorization": GOOD}
    r = c.get(f"/v1/communities/{cid}/catchup", headers=h)
    assert r.status_code == 200 and r.json()["digest_id"] and r.json()["unread_total"] == 60
    assert c.get(f"/v1/communities/{uid()}/catchup", headers=h).status_code == 404
    assert c.get("/v1/communities/not-a-uuid/catchup", headers=h).status_code == 400


def test_catchup_sse_streams_scope_channel_then_digest(ctx: tuple[TestClient, str, str]) -> None:
    c, cid, _ = ctx
    with c.stream(
        "GET", f"/v1/communities/{cid}/catchup", headers={"Authorization": GOOD, "Accept": "text/event-stream"}
    ) as r:
        assert r.status_code == 200 and r.headers["content-type"].startswith("text/event-stream")
        events = [line.split(": ", 1)[1] for line in r.iter_lines() if line.startswith("event: ")]
    assert events[0] == "scope" and events[-1] == "digest" and "channel" in events


def test_settings_etag_and_validation(ctx: tuple[TestClient, str, str]) -> None:
    c, _, _ = ctx
    h = {"Authorization": GOOD}
    r = c.get("/v1/me/catchup-settings", headers=h)
    assert r.status_code == 200 and r.headers["ETag"] == '"0"' and r.json()["daily_enabled"] is False
    body = {"daily_enabled": True, "delivery_local_time": "06:45", "timezone": "Asia/Ho_Chi_Minh", "language": "en"}
    r = c.put("/v1/me/catchup-settings", headers=h, json=body)
    assert r.status_code == 200 and r.headers["ETag"] == '"1"'
    assert c.put("/v1/me/catchup-settings", headers={**h, "If-Match": '"9"'}, json=body).status_code == 412
    assert c.put("/v1/me/catchup-settings", headers=h, json={**body, "language": "fr"}).status_code == 422
    bad = c.put("/v1/me/catchup-settings", headers={**h, "If-Match": '"1"'}, json={**body, "timezone": "Nope/Nope"})
    assert bad.status_code == 400


def test_overview_and_daily(ctx: tuple[TestClient, str, str]) -> None:
    c, cid, _ = ctx
    h = {"Authorization": GOOD}
    r = c.get(f"/v1/me/catchup/overview?community_id={cid}&community_id={uid()}", headers=h)
    assert r.status_code == 200 and [i["community_id"] for i in r.json()["items"]] == [cid]
    assert c.get("/v1/me/catchup/overview", headers=h).status_code == 400
    assert c.get("/v1/me/catchup/overview?community_id=x", headers=h).status_code == 400
    d = c.get("/v1/me/daily-digest?date=2026-12-07", headers=h)
    assert d.status_code == 200 and d.json() == {"date": "2026-12-07", "state": "NONE", "digests": []}


def test_feedback(ctx: tuple[TestClient, str, str]) -> None:
    c, cid, _ = ctx
    h = {"Authorization": GOOD}
    digest = c.get(f"/v1/communities/{cid}/catchup", headers=h).json()["digest_id"]
    assert c.post(f"/v1/digests/{digest}/feedback", headers=h, json={"rating": 1}).status_code == 204
    assert c.post(f"/v1/digests/{uid()}/feedback", headers=h, json={"rating": 1}).status_code == 404
    assert c.post(f"/v1/digests/{digest}/feedback", headers=h, json={"rating": 3}).status_code == 422


def test_health(ctx: tuple[TestClient, str, str]) -> None:
    c, _, _ = ctx
    assert c.get("/health/live").json() == {"status": "ok"}
    assert c.get("/health/ready").status_code == 200
