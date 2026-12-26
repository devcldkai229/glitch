"""Shared gRPC channel setup (GL-ADR-027): one long-lived channel per authority,
internal key in metadata, per-call deadline, status → client error mapping."""

from __future__ import annotations

from collections.abc import Awaitable, Callable
from typing import TypeVar

import grpc

from glitch_ai.clients.errors import AuthorityUnavailable, InvalidRequest, NotFound
from glitch_ai.tracing import client_span, inject, mark_error

METADATA_KEY = "x-glitch-internal-key"
T = TypeVar("T")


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
        # One CLIENT span per call; traceparent travels in the metadata, where
        # the Go server's obsgrpc.UnaryServer continues the trace.
        method = _method_name(fn)
        service, _, rpc = method.lstrip("/").partition("/")
        with client_span(method or "grpc", **{"rpc.system": "grpc", "rpc.service": service, "rpc.method": rpc}) as span:
            metadata = (*self._metadata, *inject({}).items())
            try:
                return await fn(request, metadata=metadata, timeout=timeout_s or self.timeout_s)
            except grpc.aio.AioRpcError as e:
                span.set_attribute("rpc.grpc.status_code", e.code().value[0])
                mark_error(span, e.code().name)
                raise _map(e) from e

    async def aclose(self) -> None:
        await self._channel.close()


def _method_name(fn: object) -> str:
    raw = getattr(fn, "_method", b"")
    return raw.decode() if isinstance(raw, bytes) else str(raw or "")


def _map(e: grpc.aio.AioRpcError) -> Exception:
    code = e.code()
    if code == grpc.StatusCode.NOT_FOUND:
        return NotFound(code.name)
    if code == grpc.StatusCode.INVALID_ARGUMENT:
        return InvalidRequest(code.name)
    return AuthorityUnavailable(code.name)
