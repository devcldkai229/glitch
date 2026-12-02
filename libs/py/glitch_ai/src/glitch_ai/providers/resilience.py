"""Circuit breaker and concurrency gate shared by every provider call.

Both are per-process and per (provider, model). A local GPU serves only a few
generations at once, so the gate sheds load quickly (ProviderBusy) instead of
letting requests pile up behind it; callers then answer without the model
(e.g. lexical results) rather than time out.
"""

from __future__ import annotations

import asyncio
import time
from collections import deque
from collections.abc import AsyncIterator, Callable
from contextlib import asynccontextmanager

from glitch_ai.providers.errors import CircuitOpen, ProviderBusy


class CircuitBreaker:
    """Opens after `threshold` failures within `window_s`; half-opens after `cooldown_s`."""

    def __init__(
        self,
        threshold: int = 5,
        window_s: float = 30.0,
        cooldown_s: float = 30.0,
        clock: Callable[[], float] = time.monotonic,
    ) -> None:
        self.threshold = threshold
        self.window_s = window_s
        self.cooldown_s = cooldown_s
        self._clock = clock
        self._failures: deque[float] = deque()
        self._opened_at: float | None = None
        self._trial_in_flight = False

    @property
    def state(self) -> str:
        if self._opened_at is None:
            return "closed"
        if self._clock() - self._opened_at >= self.cooldown_s:
            return "half_open"
        return "open"

    def before_call(self) -> None:
        st = self.state
        if st == "open":
            raise CircuitOpen("circuit open")
        if st == "half_open":
            if self._trial_in_flight:
                raise CircuitOpen("circuit half-open: trial in flight")
            self._trial_in_flight = True

    def record_success(self) -> None:
        self._failures.clear()
        self._opened_at = None
        self._trial_in_flight = False

    def record_failure(self) -> None:
        now = self._clock()
        if self._opened_at is not None:
            # Failed trial: stay open for another cooldown.
            self._opened_at = now
            self._trial_in_flight = False
            return
        self._failures.append(now)
        while self._failures and now - self._failures[0] > self.window_s:
            self._failures.popleft()
        if len(self._failures) >= self.threshold:
            self._opened_at = now
            self._failures.clear()

    def release_trial(self) -> None:
        """Call when a half-open trial ended without a verdict (e.g. cancelled)."""
        self._trial_in_flight = False


class ConcurrencyGate:
    """Bounded concurrency with a short admission wait."""

    def __init__(self, limit: int, wait_s: float) -> None:
        self.limit = limit
        self.wait_s = wait_s
        self._sem = asyncio.Semaphore(limit)
        self.in_flight = 0

    @asynccontextmanager
    async def slot(self) -> AsyncIterator[None]:
        try:
            await asyncio.wait_for(self._sem.acquire(), timeout=self.wait_s)
        except TimeoutError as e:
            raise ProviderBusy("provider busy") from e
        self.in_flight += 1
        try:
            yield
        finally:
            self.in_flight -= 1
            self._sem.release()
