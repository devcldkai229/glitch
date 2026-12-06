"""Token-bucket rate limiting in Redis (one Lua call, Redis clock)."""

from __future__ import annotations

from dataclasses import dataclass
from typing import cast

from redis.asyncio import Redis

_BUCKET = """
local cap = tonumber(ARGV[1])
local rate = tonumber(ARGV[2])
local cost = tonumber(ARGV[3])
local t = redis.call('TIME')
local now = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)
local s = redis.call('HMGET', KEYS[1], 'tokens', 'ts')
local tokens = tonumber(s[1]) or cap
local ts = tonumber(s[2]) or now
tokens = math.min(cap, tokens + (now - ts) * rate / 1000)
local allowed = 0
local retry = 0
if tokens >= cost then
  tokens = tokens - cost
  allowed = 1
else
  retry = math.ceil((cost - tokens) * 1000 / rate)
end
redis.call('HSET', KEYS[1], 'tokens', tokens, 'ts', now)
redis.call('PEXPIRE', KEYS[1], math.ceil(cap * 1000 / rate) + 1000)
return {allowed, retry}
"""


@dataclass(frozen=True)
class Limit:
    capacity: int
    per_second: float


@dataclass(frozen=True)
class Decision:
    allowed: bool
    retry_after_ms: int


class RateLimiter:
    def __init__(self, redis: Redis, prefix: str = "rl") -> None:
        self._script = redis.register_script(_BUCKET)
        self._prefix = prefix

    async def hit(self, scope: str, key: str, limit: Limit, cost: int = 1) -> Decision:
        res = cast(
            list[int],
            await self._script(keys=[f"{self._prefix}:{scope}:{key}"], args=[limit.capacity, limit.per_second, cost]),
        )
        return Decision(allowed=int(res[0]) == 1, retry_after_ms=int(res[1]))
