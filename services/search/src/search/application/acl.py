"""Two-layer ACL (foundation §4).

Layer 1 (pre-filter): the channels a user can read in one community, from
Community ReadableChannels, cached in Redis for the decision TTL (5 s), so a
burst of searches costs one gRPC call. Layer 2 (content time): a fresh
CheckBatch for exactly the channels of the evidence, never cached.
Community unavailable → AuthorityUnavailable (fail closed, 503).
"""

from __future__ import annotations

import contextlib
import json
from collections.abc import Sequence

from redis.asyncio import Redis

from glitch_ai.clients.community import CommunityAuthz, ReadableChannels


class Acl:
    def __init__(self, community: CommunityAuthz, redis: Redis, *, max_ttl_s: float = 5.0) -> None:
        self.community = community
        self.redis = redis
        self.max_ttl_s = max_ttl_s

    @staticmethod
    def _key(user_id: str, community_id: str) -> str:
        return f"search:acl:{user_id}:{community_id}"

    async def readable(self, user_id: str, community_id: str) -> ReadableChannels:
        key = self._key(user_id, community_id)
        try:
            raw = await self.redis.get(key)
        except Exception:
            raw = None  # cache is an optimisation only
        if raw:
            d = json.loads(raw)
            return ReadableChannels(
                channel_ids=frozenset(d["c"]),
                policy_version=int(d["p"]),
                ttl_ms=int(d["t"]),
                ai_enabled=bool(d["a"]),
                ai_disabled_channel_ids=frozenset(d["x"]),
            )
        rc = await self.community.readable_channels(user_id, community_id)
        ttl_ms = int(min(rc.ttl_ms or 5000, self.max_ttl_s * 1000))
        if ttl_ms > 0:
            payload = json.dumps(
                {
                    "c": sorted(rc.channel_ids),
                    "p": rc.policy_version,
                    "t": rc.ttl_ms,
                    "a": rc.ai_enabled,
                    "x": sorted(rc.ai_disabled_channel_ids),
                }
            )
            with contextlib.suppress(Exception):  # cache write is best effort
                await self.redis.set(key, payload, px=ttl_ms)
        return rc

    async def recheck(self, user_id: str, channel_ids: Sequence[str]) -> set[str]:
        if not channel_ids:
            return set()
        return await self.community.allowed_channels(user_id, channel_ids)
