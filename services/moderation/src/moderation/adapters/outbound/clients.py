"""Messaging (files findings, MESSAGING_MODERATION_KEY) and the Redis flood counter."""

from __future__ import annotations

import hashlib
import logging

import httpx
from redis.asyncio import Redis

from glitch_ai.clients.http import send
from moderation.application.ports import Filed, Subject
from moderation.domain.policy import Finding
from moderation.domain.text import normalize

log = logging.getLogger("moderation.clients")

FLOOD_WINDOW_S = 60


class MessagingModeration:
    def __init__(self, base_url: str, key: str, *, timeout_s: float = 4.0) -> None:
        self._http = httpx.AsyncClient(
            base_url=base_url.rstrip("/"), timeout=timeout_s, headers={"X-Glitch-Internal-Key": key}
        )

    async def moderate(self, s: Subject, f: Finding) -> Filed:
        resp = await send(
            self._http,
            "POST",
            f"/internal/v1/channels/{s.channel_id}/messages/{s.message_id}/moderation",
            "messaging.moderate",
            json={
                "content_revision": s.content_revision,
                "action": f.action,
                "reason": f.reason,
                "category": f.category,
                "confidence": round(f.score, 4),
                "note": f.category if f.reason == "OTHER" else "",
            },
        )
        d = resp.json()
        return Filed(bool(d.get("filed")), bool(d.get("hidden")), bool(d.get("stale")))

    async def aclose(self) -> None:
        await self._http.aclose()


class RedisFlood:
    """Counts one author repeating one text. Keys hold a hash, never the text."""

    def __init__(self, redis: Redis) -> None:
        self.redis = redis

    async def repeats(self, s: Subject) -> int:
        if not s.author_id:
            return 0
        text = hashlib.sha256(normalize(s.text).encode()).hexdigest()[:24]
        key = f"mod:flood:{s.community_id}:{s.author_id}:{text}"
        try:
            # A set of message ids: a redelivered event is not a second message.
            async with self.redis.pipeline(transaction=True) as p:
                p.sadd(key, s.message_id)
                p.expire(key, FLOOD_WINDOW_S, nx=True)
                p.scard(key)
                return int((await p.execute())[-1])
        except Exception:
            log.warning("flood counter unavailable")
            return 0
