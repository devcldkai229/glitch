"""Transient caption bus on Redis Streams (AI-10 §6.2).

- `interp:cap:{sid}:orig`   final segments in the spoken language;
- `interp:cap:{sid}:{lang}` the same segments translated into `lang` (entries
  carry the original too, so a listener can toggle without a second stream);
- `interp:langs:{sid}`      ZSET of languages listeners asked for, scored by
  their last heartbeat: the worker translates only into live languages.

Streams are capped (MAXLEN ~500) and expire 10 minutes after the last
write. Nothing here is durable: no transcript is kept (GL-ADR-062).
"""

from __future__ import annotations

import json
import time
from typing import Any

from redis.asyncio import Redis

STREAM_MAXLEN = 500
STREAM_TTL_S = 600
LANG_TTL_S = 45


def stream_key(session_id: str, lang: str | None) -> str:
    return f"interp:cap:{session_id}:{lang or 'orig'}"


def langs_key(session_id: str) -> str:
    return f"interp:langs:{session_id}"


class CaptionBus:
    def __init__(self, redis: Redis) -> None:
        self.redis = redis

    async def publish(self, session_id: str, lang: str | None, event: dict[str, Any]) -> str:
        key = stream_key(session_id, lang)
        entry_id = await self.redis.xadd(
            key, {"d": json.dumps(event, ensure_ascii=False)}, maxlen=STREAM_MAXLEN, approximate=True
        )
        await self.redis.expire(key, STREAM_TTL_S)
        return str(entry_id)

    async def want(self, session_id: str, lang: str) -> None:
        """A listener heartbeat for a translated stream."""
        key = langs_key(session_id)
        await self.redis.zadd(key, {lang: time.time()})
        await self.redis.expire(key, STREAM_TTL_S)

    async def wanted(self, session_id: str) -> list[str]:
        key = langs_key(session_id)
        now = time.time()
        await self.redis.zremrangebyscore(key, 0, now - LANG_TTL_S)
        return [str(x) for x in await self.redis.zrangebyscore(key, now - LANG_TTL_S, "+inf")]

    async def read(
        self, session_id: str, lang: str | None, after: str, *, block_ms: int, count: int = 50
    ) -> list[tuple[str, dict[str, Any]]]:
        res: Any = await self.redis.xread({stream_key(session_id, lang): after}, count=count, block=block_ms)
        out: list[tuple[str, dict[str, Any]]] = []
        for _key, entries in res or []:
            for entry_id, fields in entries:
                raw = fields.get("d") if isinstance(fields, dict) else None
                if raw:
                    try:
                        out.append((str(entry_id), json.loads(raw)))
                    except ValueError:
                        continue
        return out

    async def drop(self, session_id: str, langs: list[str]) -> None:
        """Session ended: captions go away now, not at TTL."""
        keys = [stream_key(session_id, None), langs_key(session_id)] + [stream_key(session_id, x) for x in langs]
        await self.redis.delete(*keys)
