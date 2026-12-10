"""HTTP adapter and control plane: token required, actor from the token,
Community decides (404 hidden, 403 not a manager), consent, versions, the
internal key."""

from __future__ import annotations

from collections.abc import Iterator
from dataclasses import replace
from datetime import UTC, datetime
from types import SimpleNamespace
from typing import Any

import pytest
from fastapi.testclient import TestClient

from glitch_ai.auth.verifier import Claims, InvalidToken, MissingToken
from glitch_ai.clients.identity import InactiveUser
from lens.adapters.http.app import create_app
from lens.adapters.postgres.store import AuditEvent
from lens.application.service import LensService
from lens.domain.model import CONSENT_VERSION, Chunk
from tests.unit.fakes import FakeCommunity, FakeStore, FakeUsage, FakeVisibility, uid

INTERNAL = "k" * 40
WEBHOOK = "w" * 40


class FakeVerifier:
    async def verify(self, header: str | None) -> Claims:
        if not header:
            raise MissingToken("missing")
        if not header.startswith("Bearer user:"):
            raise InvalidToken("bad")
        return Claims(
            subject=header.removeprefix("Bearer user:"),
            issuer="https://auth.glitch.local",
            client_id="glitch-web",
            token_use="access",
        )

    async def aclose(self) -> None:
        return None


class FakeUsers:
    async def resolve(self, issuer: str, subject: str) -> Any:
        if subject == "inactive":
            raise InactiveUser("inactive")
        return SimpleNamespace(id=subject)


class FakeRate:
    async def hit(self, *_: Any) -> Any:
        return SimpleNamespace(allowed=True, retry_after_ms=0)


@pytest.fixture
def env() -> Iterator[SimpleNamespace]:
    reader, manager, stranger = uid(), uid(), uid()
    cid, ch = uid(), uid()
    community = FakeCommunity(
        community_of={ch: cid},
        readers={(reader, ch), (manager, ch)},
        managers={(manager, ch)},
    )
    store = FakeStore()
    svc = LensService(
        store=store,  # type: ignore[arg-type]
        community=community,
        visibility=FakeVisibility(),
        ask_budget=FakeUsage(1234),
        ask_cap=300_000,
    )

    async def ping() -> bool:
        return True

    async def aclose() -> None:
        return None

    c = SimpleNamespace(
        aclose=aclose,
        verifier=FakeVerifier(),
        users=FakeUsers(),
        service=svc,
        rate=FakeRate(),
        store=store,
        redis=SimpleNamespace(ping=ping),
        settings=SimpleNamespace(
            enabled=True, lens_internal_key=INTERNAL, github=SimpleNamespace(webhook_secret=WEBHOOK)
        ),
    )

    async def build() -> Any:
        return c

    with TestClient(create_app(build)) as client:
        yield SimpleNamespace(
            client=client,
            store=store,
            community=community,
            settings=c.settings,
            reader=reader,
            manager=manager,
            stranger=stranger,
            cid=cid,
            ch=ch,
        )


def h(user: str, **extra: str) -> dict[str, str]:
    return {"Authorization": f"Bearer user:{user}", **extra}


def enable(e: SimpleNamespace, **body: Any) -> Any:
    payload = {"lens_enabled": True, "consent_version": CONSENT_VERSION, **body}
    return e.client.put(f"/v1/channels/{e.ch}/lens", json=payload, headers=h(e.manager))


def test_token_is_required(env: SimpleNamespace) -> None:
    assert env.client.get(f"/v1/channels/{env.ch}/lens").status_code == 401
    assert env.client.get(f"/v1/channels/{env.ch}/lens", headers={"Authorization": "Bearer x"}).status_code == 401
    r = env.client.get(f"/v1/channels/{env.ch}/lens", headers=h("inactive"))
    assert r.status_code == 403
    assert r.json()["error"] == "inactive"


def test_reader_sees_defaults_and_stranger_gets_404(env: SimpleNamespace) -> None:
    r = env.client.get(f"/v1/channels/{env.ch}/lens", headers=h(env.reader))
    assert r.status_code == 200
    body = r.json()
    assert body["lens_enabled"] is False
    assert body["version"] == 0
    assert body["consent_version"] == CONSENT_VERSION
    assert body["budgets"] == {"ask_used": 1234, "ask_cap": 300_000}
    assert r.headers["etag"] == '"0"'
    assert env.client.get(f"/v1/channels/{env.ch}/lens", headers=h(env.stranger)).status_code == 404
    assert env.client.get(f"/v1/channels/{uid()}/lens", headers=h(env.reader)).status_code == 404


def test_only_managers_enable_and_consent_must_match(env: SimpleNamespace) -> None:
    url = f"/v1/channels/{env.ch}/lens"
    body = {"lens_enabled": True, "consent_version": CONSENT_VERSION}
    assert env.client.put(url, json=body, headers=h(env.reader)).json()["error"] == "forbidden"
    assert env.client.put(url, json=body, headers=h(env.stranger)).status_code == 404
    r = env.client.put(url, json={"lens_enabled": True, "consent_version": "old"}, headers=h(env.manager))
    assert (r.status_code, r.json()["error"]) == (400, "consent_outdated")
    r = enable(env)
    assert r.status_code == 200
    assert r.json()["lens_enabled"] is True
    assert r.headers["etag"] == '"1"'


def test_updates_need_the_current_version(env: SimpleNamespace) -> None:
    assert enable(env).status_code == 200
    url = f"/v1/channels/{env.ch}/lens"
    body = {"lens_enabled": False}
    assert env.client.put(url, json=body, headers=h(env.manager)).status_code == 412  # no If-Match
    assert env.client.put(url, json=body, headers=h(env.manager, **{"If-Match": '"7"'})).status_code == 412
    r = env.client.put(url, json=body, headers=h(env.manager, **{"If-Match": '"1"'}))
    assert r.status_code == 200
    assert r.json()["lens_enabled"] is False


def test_ai_off_blocks_enabling_and_cloud_needs_lens(env: SimpleNamespace) -> None:
    env.community.ai_off_channels.add(env.ch)
    r = enable(env)
    assert (r.status_code, r.json()["error"]) == (403, "ai_disabled")
    env.community.ai_off_channels.clear()
    r = env.client.put(
        f"/v1/channels/{env.ch}/lens",
        json={"lens_enabled": False, "cloud_for_private": True, "consent_version": CONSENT_VERSION},
        headers=h(env.manager),
    )
    assert r.status_code == 400


def test_community_down_fails_closed(env: SimpleNamespace) -> None:
    env.community.down = True
    r = env.client.get(f"/v1/channels/{env.ch}/lens", headers=h(env.reader))
    assert r.status_code == 503


def test_disabling_stops_serving_every_source(env: SimpleNamespace) -> None:
    enable(env)
    sid = env.store.add_source(env.ch, env.cid)
    r = env.client.put(
        f"/v1/channels/{env.ch}/lens", json={"lens_enabled": False}, headers=h(env.manager, **{"If-Match": '"1"'})
    )
    assert r.status_code == 200
    assert env.store.sources[sid].s.state == "REMOVING"


def test_sources_listing_is_paged_and_hidden_from_strangers(env: SimpleNamespace) -> None:
    for _ in range(3):
        env.store.add_source(env.ch, env.cid)
    url = f"/v1/channels/{env.ch}/lens/sources"
    r = env.client.get(url, params={"limit": 2}, headers=h(env.reader))
    assert r.status_code == 200
    page = r.json()
    assert len(page["items"]) == 2
    assert page["next_cursor"]
    r2 = env.client.get(url, params={"limit": 2, "cursor": page["next_cursor"]}, headers=h(env.reader))
    assert len(r2.json()["items"]) == 1
    assert r2.json()["next_cursor"] is None
    assert env.client.get(url, headers=h(env.stranger)).status_code == 404
    assert env.client.get(url, params={"limit": 51}, headers=h(env.reader)).status_code == 422


def test_remove_binding_rules(env: SimpleNamespace) -> None:
    mine = env.store.add_source(env.ch, env.cid, kind="URL", granted_by=env.reader)
    theirs = env.store.add_source(env.ch, env.cid, kind="URL", granted_by=env.manager)
    # A reader may remove what they granted, not what someone else granted.
    assert env.client.delete(f"/v1/lens/bindings/{theirs}", headers=h(env.reader)).status_code == 403
    assert env.client.delete(f"/v1/lens/bindings/{mine}", headers=h(env.reader)).status_code == 202
    # A stranger cannot even learn that the binding exists.
    assert env.client.delete(f"/v1/lens/bindings/{theirs}", headers=h(env.stranger)).status_code == 404
    assert env.client.delete(f"/v1/lens/bindings/{theirs}", headers=h(env.manager)).status_code == 202
    assert env.client.delete(f"/v1/lens/bindings/{theirs}", headers=h(env.manager)).status_code == 404
    assert env.store.removed == [(mine, "UNBOUND"), (theirs, "UNBOUND")]
    # The audit names the user who removed each one (the actor comes from the token).
    assert env.store.audit_actors == [("SOURCE_REMOVED", env.reader), ("SOURCE_REMOVED", env.manager)]


def _event(n: int, action: str = "SOURCE_ADDED") -> AuditEvent:
    return AuditEvent(
        id=f"00000000-0000-7000-8000-{n:012d}",
        at=datetime(2026, 12, 10, tzinfo=UTC),
        actor_type="SYSTEM",
        actor_id=None,
        action=action,
        target_type="SOURCE",
        target_id=None,
        reason=None,
        details={"kind": "URL"},
    )


def test_audit_is_for_managers_newest_first_and_paged(env: SimpleNamespace) -> None:
    other = uid()
    env.store.audit = [(env.ch, _event(n)) for n in range(1, 6)] + [(other, _event(9, "SOURCE_PURGED"))]
    url = f"/v1/channels/{env.ch}/lens/audit"
    assert env.client.get(url, headers=h(env.reader)).status_code == 403  # readers do not see who did what
    assert env.client.get(url, headers=h(env.stranger)).status_code == 404  # nor learn the channel exists
    assert env.client.get(url).status_code == 401
    r = env.client.get(url, params={"limit": 2}, headers=h(env.manager))
    assert r.status_code == 200 and r.headers["cache-control"] == "no-store"
    body = r.json()
    assert [e["id"][-1] for e in body["items"]] == ["5", "4"]  # newest first, never another channel's rows
    nxt = env.client.get(url, params={"limit": 2, "cursor": body["next_cursor"]}, headers=h(env.manager)).json()
    assert [e["id"][-1] for e in nxt["items"]] == ["3", "2"]
    last = env.client.get(url, params={"limit": 2, "cursor": nxt["next_cursor"]}, headers=h(env.manager)).json()
    assert [e["id"][-1] for e in last["items"]] == ["1"] and last["next_cursor"] is None
    assert env.client.get(url, params={"cursor": "nope"}, headers=h(env.manager)).status_code == 400
    assert env.client.get(url, params={"limit": 101}, headers=h(env.manager)).status_code in (400, 422)


def test_internal_chunks_key_and_states(env: SimpleNamespace) -> None:
    sid = env.store.add_source(env.ch, env.cid)
    aid = uid()
    env.store.artifacts.append({"artifact_id": aid, "source_id": sid, "version": 2, "chunks": [Chunk(0, "p.1", "x")]})
    url = "/internal/v1/artifacts/chunks"
    body = {"artifact_id": aid, "artifact_version": 2}
    assert env.client.post(url, json=body).status_code == 401
    assert env.client.post(url, json=body, headers={"X-Glitch-Internal-Key": "wrong"}).status_code == 401
    ok = env.client.post(url, json=body, headers={"X-Glitch-Internal-Key": INTERNAL})
    assert ok.status_code == 200
    assert ok.json()["chunks"] == [{"ordinal": 0, "anchor": "p.1", "text": "x"}]
    stale = env.client.post(url, json={**body, "artifact_version": 1}, headers={"X-Glitch-Internal-Key": INTERNAL})
    assert stale.status_code == 409  # superseded: Search acks and skips
    env.store.sources[sid].s = replace(env.store.sources[sid].s, state="REMOVING")
    assert env.client.post(url, json=body, headers={"X-Glitch-Internal-Key": INTERNAL}).status_code == 404
    env.settings.lens_internal_key = ""
    assert env.client.post(url, json=body, headers={"X-Glitch-Internal-Key": INTERNAL}).status_code == 503


# ---- #13 GitHub webhook -----------------------------------------------------------


def _signed(body: bytes, secret: str = WEBHOOK) -> str:
    import hashlib
    import hmac

    return "sha256=" + hmac.new(secret.encode(), body, hashlib.sha256).hexdigest()


def test_webhook_needs_a_valid_signature_and_only_schedules(env: SimpleNamespace) -> None:
    import json

    calls: list[dict[str, Any]] = []

    async def schedule_github(**kw: Any) -> int:
        calls.append(kw)
        return 1

    env.store.schedule_github = schedule_github
    body = json.dumps({"ref": "refs/heads/main", "repository": {"id": 11}}).encode()
    url = "/v1/github/webhook"
    assert env.client.post(url, content=body, headers={"X-GitHub-Event": "push"}).status_code == 401
    bad = {"X-GitHub-Event": "push", "X-Hub-Signature-256": _signed(body, "x" * 40)}
    assert env.client.post(url, content=body, headers=bad).status_code == 401
    assert calls == []
    ok = {"X-GitHub-Event": "push", "X-Hub-Signature-256": _signed(body)}
    assert env.client.post(url, content=body, headers=ok).status_code == 204
    assert calls == [{"repo_ids": [11], "branch": "main"}]
    gone = json.dumps({"action": "deleted", "installation": {"id": 7}}).encode()
    r = env.client.post(
        url, content=gone, headers={"X-GitHub-Event": "installation", "X-Hub-Signature-256": _signed(gone)}
    )
    assert r.status_code == 204
    assert calls[-1] == {"installation_id": 7}


def test_webhook_malformed_content_length_is_400(env: SimpleNamespace) -> None:
    r = env.client.post(
        "/v1/github/webhook", content=b"{}", headers={"Content-Length": "abc", "X-GitHub-Event": "push"}
    )
    assert r.status_code in (400, 413)  # never a 500


def test_webhook_is_not_mounted_without_a_secret(env: SimpleNamespace) -> None:
    env.settings.github.webhook_secret = ""
    assert env.client.post("/v1/github/webhook", content=b"{}").status_code == 404


# ---- #11 / #12 Quick Ask routes ------------------------------------------------------


def test_ask_route_streams_sse_and_json(env: SimpleNamespace) -> None:
    from lens.application.ask import Prepared

    class FakeAsk:
        async def prepare(self, user_id: str, channel_id: str, question: str) -> Prepared:
            return Prepared("a1", user_id, channel_id, env.cid, question, status="")

        async def stream(self, p: Prepared) -> Any:
            yield "evidence", {"ask_id": p.ask_id, "items": []}
            yield "delta", {"text": "Hi [E1]"}
            yield "done", {"ask_id": p.ask_id, "status": "ANSWERED", "answer_md": "Hi [E1]"}

        async def feedback(self, user_id: str, ask_id: str, rating: int, reason: str | None) -> bool:
            return user_id == env.reader

    env.client.app.state.container.ask = FakeAsk()
    url = f"/v1/channels/{env.ch}/lens/ask"
    r = env.client.post(url, json={"question": "q"}, headers=h(env.reader, Accept="text/event-stream"))
    assert r.status_code == 200 and r.headers["content-type"].startswith("text/event-stream")
    assert r.text.startswith("event: evidence\ndata: ") and "event: done" in r.text
    r = env.client.post(url, json={"question": "q"}, headers=h(env.reader))
    assert r.json()["status"] == "ANSWERED" and r.headers["x-ask-id"] == "a1"
    assert env.client.post(url, json={"question": "q"}).status_code == 401
    assert env.client.post(url, json={"question": ""}, headers=h(env.reader)).status_code == 422
    r = env.client.post(url, json={"question": "q", "image_asset_id": uid()}, headers=h(env.reader))
    assert r.json()["error"] == "image_not_supported"
    fb = f"/v1/lens/asks/{uid()}/feedback"
    assert env.client.post(fb, json={"rating": 1}, headers=h(env.reader)).status_code == 204
    assert env.client.post(fb, json={"rating": 1}, headers=h(env.manager)).status_code == 404
    assert env.client.post(fb, json={"rating": 5}, headers=h(env.reader)).status_code == 422
