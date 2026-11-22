"""Monthly token budget per community (foundation §4 Budget).

reserve(estimate) → commit(actual) or release(). Reservation and the cap
check are one Lua script, so concurrent requests cannot overshoot the cap.
Until Subscription exposes an AI quota this is the authority for AI spend;
the key is `ai:budget:{community}:{yyyymm}`.
"""

from __future__ import annotations

import time
from dataclasses import dataclass
from typing import Any, cast

from redis.asyncio import Redis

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
        res = cast(int, await self._reserve(keys=[key], args=[est, self.cap, _TTL_S]))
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
