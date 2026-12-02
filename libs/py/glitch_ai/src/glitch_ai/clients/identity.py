"""Identity user resolution: (issuer, subject) → user id, ACTIVE only."""

from __future__ import annotations

import time
from collections import OrderedDict
from dataclasses import dataclass
from typing import Protocol

from glitch_ai.clients.errors import NotFound
from glitch_ai.clients.grpc_base import GrpcAuthority
from glitch_ai.gen.identity.v1 import users_pb2, users_pb2_grpc


class InactiveUser(Exception):
    """No profile, or the account is not ACTIVE (403)."""


@dataclass(frozen=True)
class ResolvedUser:
    id: str
    status: str


class UserResolver(Protocol):
    async def resolve(self, issuer: str, subject: str) -> ResolvedUser: ...


class GrpcUserResolver:
    """Caches ACTIVE resolutions briefly (default 60s, bounded LRU)."""

    def __init__(self, addr: str, internal_key: str, *, ttl_s: float = 60.0, max_entries: int = 10_000) -> None:
        self._g = GrpcAuthority(addr, internal_key)
        self._stub = users_pb2_grpc.UsersServiceStub(self._g.channel)  # type: ignore[no-untyped-call]
        self._ttl = ttl_s
        self._max = max_entries
        self._cache: OrderedDict[tuple[str, str], tuple[float, ResolvedUser]] = OrderedDict()

    async def resolve(self, issuer: str, subject: str) -> ResolvedUser:
        key = (issuer, subject)
        hit = self._cache.get(key)
        now = time.monotonic()
        if hit and now - hit[0] < self._ttl:
            self._cache.move_to_end(key)
            return hit[1]
        try:
            req = users_pb2.ResolveByOIDCRequest(issuer=issuer, subject=subject)
            r = await self._g.call(self._stub.ResolveByOIDC, req)
        except NotFound as e:
            raise InactiveUser("no profile") from e
        user = ResolvedUser(id=r.id, status=r.status)
        if user.status != "ACTIVE":
            self._cache.pop(key, None)
            raise InactiveUser("account not active")
        self._cache[key] = (now, user)
        if len(self._cache) > self._max:
            self._cache.popitem(last=False)
        return user

    async def aclose(self) -> None:
        await self._g.aclose()
