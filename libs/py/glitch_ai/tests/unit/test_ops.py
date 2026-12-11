"""Operators' runtime switches and the AI /ops/v1 routes (GL-ADR-068)."""

from __future__ import annotations

from types import SimpleNamespace

import httpx
import pytest
from fastapi import FastAPI
from fastapi.testclient import TestClient

from glitch_ai.opsflags import OpsFlags, ops_flags
from glitch_ai.providers.errors import ProviderUnavailable
from glitch_ai.providers.ports import ChatMessage
from glitch_ai.providers.registry import ProviderRegistry, RegistryConfig

CONFIG = {"profiles": {"lens.ask": {"chain": ["fake:a", "ollama:b"]}}}


@pytest.fixture(autouse=True)
def _reset():
    yield
    ops_flags.set_local({})


async def test_flags_keep_the_last_values_when_identity_is_down():
    up = True

    def handler(_: httpx.Request) -> httpx.Response:
        if not up:
            return httpx.Response(503)
        flag = {"key": "ai.feature.lens", "scope_type": "global", "scope_id": "", "value": False}
        return httpx.Response(200, json={"flags": [flag]})

    f = OpsFlags("http://identity", "k", transport=httpx.MockTransport(handler))
    assert not f.stopped("lens")  # nothing read yet: on
    await f.ensure()
    assert f.stopped("lens") and not f.stopped("qa")
    up, f._at = False, None
    await f.ensure()
    assert f.stopped("lens")


async def test_scopes_and_caps():
    ops_flags.set_local(
        {
            ("ai.feature.lens", "community", "c1"): False,
            ("ai.feature.lens", "channel", "ch2"): False,
            ("ai.budget.monthly_tokens", "global", ""): 100,
            ("ai.budget.monthly_tokens", "community", "c1"): 5,
        }
    )
    assert not await ops_flags.allowed("lens", "c1", "x")
    assert not await ops_flags.allowed("lens", "c2", "ch2")
    assert await ops_flags.allowed("lens", "c2", "x") and await ops_flags.allowed("interpreter", "c1", "x")
    assert (ops_flags.monthly_cap("c1", 9), ops_flags.monthly_cap("c2", 9)) == (5, 100)


async def test_the_registry_obeys_the_switches():
    reg = ProviderRegistry(RegistryConfig.from_mapping(CONFIG), allow_paid=False)
    chat = reg.chat("lens.ask")
    req = chat.request([ChatMessage(role="user", content="hi")])
    await chat.generate(req)
    ops_flags.set_local({("ai.feature.lens", "global", ""): False})
    with pytest.raises(ProviderUnavailable):
        await chat.generate(req)
    ops_flags.set_local({("ai.provider.fake", "global", ""): False, ("ai.provider.ollama", "global", ""): False})
    with pytest.raises(ProviderUnavailable):
        async for _ in chat.stream(req):
            pass


def test_ops_routes_need_the_ops_realm():
    from glitch_ai.ops import mount_ops

    app = FastAPI()
    app.state.container = SimpleNamespace()
    mount_ops(app, "lens", lens_audit=True)
    c = TestClient(app)
    for path in ("/ops/v1/usage", "/ops/v1/lens-audit?channel_id=00000000-0000-0000-0000-000000000001"):
        r = c.get(path)
        assert r.status_code == 503 and r.json()["error"] == "ops_disabled"


async def test_budget_usage_reads_both_counters():
    from glitch_ai.ops import budget_usage

    data = {b"ai:budget:c1:202612": b"7", b"ai:budget:lens.ask:c2:202612": b"9", b"ai:budget:odd": b"1"}

    class R:
        async def scan_iter(self, match: str, count: int):
            for k in data:
                yield k

        async def mget(self, names):
            return [data[n.encode()] for n in names]

    assert [(r["workload"], r["scope"], r["used"]) for r in await budget_usage(R())] == [
        ("lens.ask", "c2", 9),
        ("ai.ask", "c1", 7),
    ]
