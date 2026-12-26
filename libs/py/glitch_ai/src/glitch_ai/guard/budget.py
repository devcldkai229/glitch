"""Monthly token budget per community (foundation §4 Budget).

reserve(estimate) → commit(actual) or release(). Reservation and the cap
check are one Lua script, so concurrent requests cannot overshoot the cap.
Until Subscription exposes an AI quota this is the authority for AI spend;
the key is `ai:budget:{community}:{yyyymm}`.
"""

from __future__ import annotations

import calendar
import time
from dataclasses import dataclass
from typing import Any, cast

from redis.asyncio import Redis

from glitch_ai.opsflags import ops_flags

_RESERVE = """
local cur = tonumber(redis.call('GET', KEYS[1]) or '0')
local est = tonumber(ARGV[1])
local cap = tonumber(ARGV[2])
if cap > 0 and cur + est > cap then return -1 end
local v = redis.call('INCRBY', KEYS[1], est)
redis.call('EXPIRE', KEYS[1], tonumber(ARGV[3]))
return v
"""

_ADJUST = """
local v = redis.call('INCRBY', KEYS[1], tonumber(ARGV[1]))
if v < 0 then redis.call('SET', KEYS[1], 0, 'KEEPTTL') v = 0 end
return v
"""

_TTL_S = 40 * 24 * 3600


class BudgetExceeded(Exception):
    pass


@dataclass
class Reservation:
    key: str
    estimate: int
    settled: bool = False


class BudgetGuard:
    def __init__(self, redis: Redis, monthly_cap_tokens: int, *, clock: Any = time.gmtime) -> None:
        self._redis = redis
        self.cap = monthly_cap_tokens
        self._clock = clock
        self._reserve = redis.register_script(_RESERVE)
        self._adjust = redis.register_script(_ADJUST)

    def key(self, community_id: str) -> str:
        return f"ai:budget:{community_id}:{time.strftime('%Y%m', self._clock())}"

    async def reserve(self, community_id: str, estimate_tokens: int) -> Reservation:
        key = self.key(community_id)
        est = max(1, int(estimate_tokens))
        await ops_flags.ensure()
        cap = ops_flags.monthly_cap(community_id, self.cap)
        res = cast(int, await self._reserve(keys=[key], args=[est, cap, _TTL_S]))
        if int(res) < 0:
            raise BudgetExceeded(community_id)
        return Reservation(key=key, estimate=est)

    async def commit(self, r: Reservation, actual_tokens: int) -> None:
        if r.settled:
            return
        r.settled = True
        delta = int(actual_tokens) - r.estimate
        if delta:
            await self._adjust(keys=[r.key], args=[delta])

    async def release(self, r: Reservation) -> None:
        if r.settled:
            return
        r.settled = True
        await self._adjust(keys=[r.key], args=[-r.estimate])

    async def used(self, community_id: str) -> int:
        v = await self._redis.get(self.key(community_id))
        return int(v or 0)


# ---- Per-workload hard budgets (GL-ADR-066 Q8) -------------------------------------

_PERIODS = {"month": ("%Y%m", 40 * 24 * 3600), "day": ("%Y%m%d", 2 * 24 * 3600), "hour": ("%Y%m%d%H", 2 * 3600)}


@dataclass(frozen=True)
class WorkloadLimit:
    """A hard cap of `cap` units (tokens, pages, files, requests) per period."""

    workload: str  # bounded name, e.g. "lens.ask"
    cap: int  # 0 = unlimited
    period: str  # month | day | hour

    def __post_init__(self) -> None:
        if self.period not in _PERIODS:
            raise ValueError(f"budget period must be one of {sorted(_PERIODS)}")
        if self.cap < 0:
            raise ValueError("budget cap must be >= 0")


class WorkloadBudget:
    """Hard budget for one workload; key `ai:budget:{workload}:{scope}:{period}`.

    Same reserve → commit/release protocol as BudgetGuard, but each workload
    has its own counter and period, so one AI feature can never spend
    another's allowance. A refusal carries the seconds until the period ends.
    """

    def __init__(self, redis: Redis, limit: WorkloadLimit, *, clock: Any = time.time) -> None:
        self._redis = redis
        self.limit = limit
        self._clock = clock
        self._reserve = redis.register_script(_RESERVE)
        self._adjust = redis.register_script(_ADJUST)

    def key(self, scope: str) -> str:
        fmt, _ = _PERIODS[self.limit.period]
        return f"ai:budget:{self.limit.workload}:{scope}:{time.strftime(fmt, time.gmtime(self._clock()))}"

    def seconds_to_reset(self) -> int:
        now = self._clock()
        t = time.gmtime(now)
        if self.limit.period == "hour":
            end = now - (t.tm_min * 60 + t.tm_sec) + 3600
        elif self.limit.period == "day":
            end = now - (t.tm_hour * 3600 + t.tm_min * 60 + t.tm_sec) + 86400
        else:
            y, m = (t.tm_year + 1, 1) if t.tm_mon == 12 else (t.tm_year, t.tm_mon + 1)
            end = calendar.timegm((y, m, 1, 0, 0, 0, 0, 0, 0))
        return max(1, int(end - now))

    async def reserve(self, scope: str, units: int = 1) -> Reservation:
        key = self.key(scope)
        est = max(1, int(units))
        _, ttl = _PERIODS[self.limit.period]
        cap = self.limit.cap
        if self.limit.period == "month" and self.limit.workload.endswith(".ask"):
            # Monthly question budgets count tokens: an operator may change them.
            await ops_flags.ensure()
            cap = ops_flags.monthly_cap(scope, cap)
        res = cast(int, await self._reserve(keys=[key], args=[est, cap, ttl]))
        if int(res) < 0:
            raise WorkloadBudgetExceeded(self.limit.workload, self.seconds_to_reset())
        return Reservation(key=key, estimate=est)

    async def commit(self, r: Reservation, actual: int) -> None:
        if r.settled:
            return
        r.settled = True
        delta = int(actual) - r.estimate
        if delta:
            await self._adjust(keys=[r.key], args=[delta])

    async def release(self, r: Reservation) -> None:
        if r.settled:
            return
        r.settled = True
        await self._adjust(keys=[r.key], args=[-r.estimate])

    async def used(self, scope: str) -> int:
        v = await self._redis.get(self.key(scope))
        return int(v or 0)


class WorkloadBudgetExceeded(BudgetExceeded):
    def __init__(self, workload: str, retry_after_s: int) -> None:
        super().__init__(workload)
        self.workload = workload
        self.retry_after_s = retry_after_s
