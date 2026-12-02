"""Shared gRPC channel setup (GL-ADR-027): one long-lived channel per authority,
internal key in metadata, per-call deadline, status → client error mapping."""

from __future__ import annotations

from collections.abc import Awaitable, Callable
from typing import TypeVar

import grpc

from glitch_ai.clients.errors import AuthorityUnavailable, InvalidRequest, NotFound

METADATA_KEY = "x-glitch-internal-key"
T = TypeVar("T")

_UNAVAILABLE = {
    grpc.StatusCode.UNAVAILABLE,
    grpc.StatusCode.DEADLINE_EXCEEDED,
    grpc.StatusCode.UNAUTHENTICATED,
    grpc.StatusCode.INTERNAL,
    grpc.StatusCode.UNKNOWN,
    grpc.StatusCode.RESOURCE_EXHAUSTED,
    grpc.StatusCode.UNIMPLEMENTED,
    grpc.StatusCode.CANCELLED,
}


def open_channel(addr: str) -> grpc.aio.Channel:
    return grpc.aio.insecure_channel(
        addr,
        options=[
            ("grpc.keepalive_time_ms", 60_000),
            ("grpc.keepalive_permit_without_calls", 1),
            ("grpc.max_receive_message_length", 4 << 20),
        ],
    )


class GrpcAuthority:
    def __init__(self, addr: str, internal_key: str, *, timeout_s: float = 2.0) -> None:
        if not addr or not internal_key:
            raise ValueError("gRPC address and internal key are required")
        self._channel = open_channel(addr)
        self._metadata = ((METADATA_KEY, internal_key),)
        self.timeout_s = timeout_s

    @property
    def channel(self) -> grpc.aio.Channel:
        return self._channel

    async def call(self, fn: Callable[..., Awaitable[T]], request: object, *, timeout_s: float | None = None) -> T:
        try:
            return await fn(request, metadata=self._metadata, timeout=timeout_s or self.timeout_s)
        except grpc.aio.AioRpcError as e:
            code = e.code()
            if code == grpc.StatusCode.NOT_FOUND:
                raise NotFound(code.name) from e
            if code == grpc.StatusCode.INVALID_ARGUMENT:
                raise InvalidRequest(code.name) from e
            if code in _UNAVAILABLE:
                raise AuthorityUnavailable(code.name) from e
            raise AuthorityUnavailable(code.name) from e

    async def aclose(self) -> None:
        await self._channel.close()
