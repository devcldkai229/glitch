"""SessionRunner._keep_lease: long work keeps the lease; a moved fence stops it."""

from __future__ import annotations

import asyncio
from types import SimpleNamespace
from typing import Any

import pytest

from voice_memory.application import worker
from voice_memory.application.worker import LeaseLost, SessionRunner


class _Store:
    def __init__(self, lose_after: int | None) -> None:
        self.renewals, self.lose_after = 0, lose_after

    async def renew(self, session_id: str, fence: int, *, lease_s: int) -> Any:
        self.renewals += 1
        return None if self.lose_after is not None and self.renewals > self.lose_after else object()


def _runner(store: _Store) -> SessionRunner:
    r = object.__new__(SessionRunner)
    r.s = SimpleNamespace(id="s1")  # type: ignore[assignment]
    r.fence = 7
    r._store = store  # type: ignore[assignment]
    return r


async def test_long_work_renews_the_lease(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(worker, "RENEW_EVERY_S", 0.02)
    store = _Store(lose_after=None)

    async def work() -> str:
        await asyncio.sleep(0.1)
        return "report"

    assert await _runner(store)._keep_lease(work()) == "report"
    assert store.renewals >= 3


async def test_lost_lease_cancels_the_work(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(worker, "RENEW_EVERY_S", 0.02)
    cancelled = asyncio.Event()

    async def work() -> str:
        try:
            await asyncio.sleep(5)
        except asyncio.CancelledError:
            cancelled.set()
            raise
        return "late"

    with pytest.raises(LeaseLost):
        await _runner(_Store(lose_after=1))._keep_lease(work())
    assert cancelled.is_set()
