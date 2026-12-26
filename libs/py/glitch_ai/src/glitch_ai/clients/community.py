"""Community authorization client (the ACL authority, GL-ADR-010/027)."""

from __future__ import annotations

from collections.abc import Sequence
from dataclasses import dataclass, field
from typing import Protocol

from glitch_ai.clients.grpc_base import GrpcAuthority
from glitch_ai.gen.community.v1 import authz_pb2, authz_pb2_grpc

READ_NEED = ("VIEW_CHANNEL", "READ_HISTORY")
MAX_CHECK_BATCH = 100
MAX_COMMUNITY_PAGE = 1000


@dataclass(frozen=True)
class ReadableChannels:
    channel_ids: frozenset[str]
    policy_version: int
    ttl_ms: int
    ai_enabled: bool
    ai_disabled_channel_ids: frozenset[str] = field(default_factory=frozenset)

    @property
    def ai_channel_ids(self) -> frozenset[str]:
        """Readable channels where AI may use content (consent + not opted out)."""
        if not self.ai_enabled:
            return frozenset()
        return self.channel_ids - self.ai_disabled_channel_ids


@dataclass(frozen=True)
class ChannelDirectory:
    community_state: str
    channels: tuple[tuple[str, str], ...]  # (id, state)
    ai_enabled: bool
    ai_disabled_channel_ids: frozenset[str]


@dataclass(frozen=True)
class ChannelDecision:
    allowed: bool
    community_id: str  # "" when Community does not own the channel (a DM, Messaging-owned)
    channel_type: str


@dataclass(frozen=True)
class CommunityDecision:
    allowed: bool
    is_owner: bool
    member_status: str


class CommunityAuthz(Protocol):
    async def readable_channels(
        self, user_id: str, community_id: str, need: Sequence[str] = READ_NEED
    ) -> ReadableChannels: ...

    async def allowed_channels(
        self, user_id: str, channel_ids: Sequence[str], need: Sequence[str] = READ_NEED
    ) -> set[str]: ...

    async def list_channels(self, community_id: str) -> ChannelDirectory: ...

    async def check(self, user_id: str, channel_id: str, need: Sequence[str] = READ_NEED) -> ChannelDecision: ...


class GrpcCommunityAuthz:
    def __init__(self, addr: str, internal_key: str, *, timeout_s: float = 2.0) -> None:
        self._g = GrpcAuthority(addr, internal_key, timeout_s=timeout_s)
        self._stub = authz_pb2_grpc.AuthzServiceStub(self._g.channel)  # type: ignore[no-untyped-call]

    async def readable_channels(
        self, user_id: str, community_id: str, need: Sequence[str] = READ_NEED
    ) -> ReadableChannels:
        r = await self._g.call(
            self._stub.ReadableChannels,
            authz_pb2.ReadableChannelsRequest(user_id=user_id, community_id=community_id, need=list(need)),
        )
        return ReadableChannels(
            channel_ids=frozenset(r.channel_ids),
            policy_version=int(r.policy_version),
            ttl_ms=int(r.ttl_ms),
            ai_enabled=bool(r.ai_enabled),
            ai_disabled_channel_ids=frozenset(r.ai_disabled_channel_ids),
        )

    async def allowed_channels(
        self, user_id: str, channel_ids: Sequence[str], need: Sequence[str] = READ_NEED
    ) -> set[str]:
        """Fresh recheck at content time (second ACL layer). Unknown → denied."""
        uniq = list(dict.fromkeys(channel_ids))
        allowed: set[str] = set()
        for i in range(0, len(uniq), MAX_CHECK_BATCH):
            part = uniq[i : i + MAX_CHECK_BATCH]
            r = await self._g.call(
                self._stub.CheckBatch, authz_pb2.CheckBatchRequest(user_id=user_id, channel_ids=part, need=list(need))
            )
            allowed.update(d.channel_id for d in r.items if d.allowed)
        return allowed

    async def list_channels(self, community_id: str) -> ChannelDirectory:
        r = await self._g.call(self._stub.ListChannels, authz_pb2.ListChannelsRequest(community_id=community_id))
        return ChannelDirectory(
            community_state=r.community_state,
            channels=tuple((c.id, c.state) for c in r.channels),
            ai_enabled=bool(r.ai_enabled),
            ai_disabled_channel_ids=frozenset(r.ai_disabled_channel_ids),
        )

    async def member_channels(self, community_id: str, need: Sequence[str] = READ_NEED) -> frozenset[str]:
        """Channels EVERY active member can read: what an answer shown to all of them may cite."""
        r = await self._g.call(
            self._stub.MemberReadableChannels,
            authz_pb2.MemberReadableChannelsRequest(community_id=community_id, need=list(need)),
        )
        return frozenset(r.channel_ids)

    async def list_communities(self, after_id: str = "", limit: int = MAX_COMMUNITY_PAGE) -> list[str]:
        """One keyset page of live community ids; shorter than `limit` = the last one."""
        r = await self._g.call(
            self._stub.ListCommunities, authz_pb2.ListCommunitiesRequest(after_id=after_id, limit=limit)
        )
        return list(r.community_ids)

    async def check(self, user_id: str, channel_id: str, need: Sequence[str] = READ_NEED) -> ChannelDecision:
        """One channel decision; community_id is empty for channels Community does not own."""
        r = await self._g.call(
            self._stub.Check, authz_pb2.CheckRequest(user_id=user_id, channel_id=channel_id, need=list(need))
        )
        return ChannelDecision(allowed=bool(r.allowed), community_id=r.community_id, channel_type=r.channel_type)

    async def community_check(self, user_id: str, community_id: str, need: Sequence[str]) -> CommunityDecision:
        """Community-level permission (MANAGE_COMMUNITY, ...); non-members are denied."""
        r = await self._g.call(
            self._stub.CommunityCheck,
            authz_pb2.CommunityCheckRequest(user_id=user_id, community_id=community_id, need=list(need)),
        )
        return CommunityDecision(allowed=bool(r.allowed), is_owner=bool(r.is_owner), member_status=r.member_status)

    async def aclose(self) -> None:
        await self._g.aclose()
