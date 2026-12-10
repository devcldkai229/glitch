"""Outbound adapters Lens adds on top of glitch_ai:

- Messaging #33/#34 (MESSAGING_LENS_KEY): channel attachments and the
  presigned GET of a CLEAN file, then the bounded download itself;
- Community `POST /internal/v1/channels/guest-visible` (Q2 and Q4);
- SNS (LocalStack only): outbox relay of `lens.*`.

No file content, URL signature or key is ever logged.
"""

from __future__ import annotations

import json
from collections.abc import Sequence
from dataclasses import dataclass
from datetime import datetime
from typing import Any
from urllib.parse import urlparse

import aioboto3
import httpx

from glitch_ai.clients.http import NotFound, Unavailable, send
from glitch_ai.tracing import client_span, inject
from lens.domain.model import MAX_FILE_BYTES, ParseRejected


@dataclass(frozen=True)
class Attachment:
    asset_id: str
    message_id: str
    seq: int
    filename: str
    content_type: str
    size: int
    scan_state: str


@dataclass(frozen=True)
class AttachmentPage:
    items: list[Attachment]
    next_after_seq: int | None


@dataclass(frozen=True)
class Download:
    url: str
    content_type: str
    filename: str
    size: int


class ScanPending(Exception):
    """Messaging has not finished scanning the file; try later."""


class MessagingFiles:
    def __init__(self, base_url: str, lens_key: str, *, timeout_s: float = 5.0) -> None:
        self.enabled = bool(base_url and lens_key)
        self._http = httpx.AsyncClient(
            base_url=base_url.rstrip("/"), timeout=timeout_s, headers={"X-Glitch-Internal-Key": lens_key}
        )
        # Presigned S3 URLs: no GLITCH header may travel there.
        self._s3 = httpx.AsyncClient(timeout=httpx.Timeout(60.0, connect=10.0), follow_redirects=False)

    async def attachments(self, channel_id: str, after_seq: int, limit: int = 100) -> AttachmentPage:
        if not self.enabled:
            raise Unavailable("messaging lens key not configured")
        r = await send(
            self._http,
            "POST",
            f"/internal/v1/channels/{channel_id}/attachments",
            "messaging.lens_attachments",
            json={"after_seq": after_seq, "limit": limit},
        )
        body = r.json()
        items = [
            Attachment(
                asset_id=str(it["asset_id"]),
                message_id=str(it["message_id"]),
                seq=int(it["seq"]),
                filename=str(it.get("filename") or ""),
                content_type=str(it.get("content_type") or ""),
                size=int(it.get("size") or 0),
                scan_state=str(it.get("scan_state") or ""),
            )
            for it in body.get("items", [])
        ]
        nxt = body.get("next_after_seq")
        return AttachmentPage(items=items, next_after_seq=int(nxt) if nxt is not None else None)

    async def download_url(self, channel_id: str, asset_id: str) -> Download:
        """NotFound: gone, not CLEAN or not in this channel. ScanPending: retry later."""
        if not self.enabled:
            raise Unavailable("messaging lens key not configured")
        path = f"/internal/v1/channels/{channel_id}/assets/{asset_id}/download-url"
        with client_span("messaging.lens_download_url", **{"http.request.method": "POST"}):
            headers = inject({})
            try:
                r = await self._http.post(path, headers=headers)
            except httpx.HTTPError as e:
                raise Unavailable("messaging.lens_download_url") from e
        if r.status_code == 409:
            raise ScanPending(asset_id)
        if r.status_code in (400, 404):
            raise NotFound("asset")
        if r.status_code != 200:
            raise Unavailable(f"messaging.lens_download_url: {r.status_code}")
        b = r.json()
        return Download(
            url=str(b["url"]),
            content_type=str(b.get("content_type") or ""),
            filename=str(b.get("filename") or ""),
            size=int(b.get("size") or 0),
        )

    async def fetch(self, d: Download, max_bytes: int = MAX_FILE_BYTES) -> bytes:
        """Stream the object, stopping at max_bytes (the size is checked, not trusted)."""
        if d.size > max_bytes:
            raise ParseRejected("too_large")
        buf = bytearray()
        try:
            async with self._s3.stream("GET", d.url) as resp:
                if resp.status_code in (403, 404):
                    raise NotFound("object")
                if resp.status_code != 200:
                    raise Unavailable(f"object http {resp.status_code}")
                async for part in resp.aiter_bytes():
                    buf.extend(part)
                    if len(buf) > max_bytes:
                        raise ParseRejected("too_large")
        except httpx.HTTPError as e:
            raise Unavailable("object download") from e
        return bytes(buf)

    async def aclose(self) -> None:
        await self._http.aclose()
        await self._s3.aclose()


class GuestVisibility:
    """Which channels guests (non-members) can read: the line between PUBLIC
    and PRIVATE data (Q2, Q4). Unknown or failing → treated as unavailable."""

    def __init__(self, base_url: str, internal_key: str, *, timeout_s: float = 3.0) -> None:
        self._http = httpx.AsyncClient(
            base_url=base_url.rstrip("/"), timeout=timeout_s, headers={"X-Glitch-Internal-Key": internal_key}
        )

    async def guest_visible(self, pairs: Sequence[tuple[str, str]]) -> set[str]:
        """pairs = (channel_id, community_id); returns the guest-visible channel ids."""
        out: set[str] = set()
        uniq = list(dict.fromkeys(pairs))
        for i in range(0, len(uniq), 300):
            part = uniq[i : i + 300]
            try:
                r = await send(
                    self._http,
                    "POST",
                    "/internal/v1/channels/guest-visible",
                    "community.guest_visible",
                    json={"channels": [{"channel_id": c, "community_id": k} for c, k in part]},
                )
            except NotFound as e:  # a 401/403 here is a key problem, not a hidden channel
                raise Unavailable("community guest-visible refused") from e
            out.update(str(x) for x in r.json().get("channel_ids", []))
        return out

    async def aclose(self) -> None:
        await self._http.aclose()


@dataclass(frozen=True)
class Retrieved:
    """Search internal retrieve (contracts/search-api.md): messages and Lens chunks,
    both already checked against the user's channel ACL and AI consent."""

    messages: list[dict[str, Any]]
    lens: list[dict[str, Any]]
    ai_enabled: bool


class SearchRetrieve:
    def __init__(self, base_url: str, internal_key: str, *, timeout_s: float = 8.0) -> None:
        self.enabled = bool(base_url and internal_key)
        self._http = httpx.AsyncClient(
            base_url=base_url.rstrip("/"), timeout=timeout_s, headers={"X-Glitch-Internal-Key": internal_key}
        )

    async def retrieve(
        self,
        *,
        user_id: str,
        community_id: str,
        channel_id: str,
        query: str,
        excluded_source_ids: Sequence[str],
        max_sensitivity: str,
        k: int = 8,
    ) -> Retrieved:
        """Search scopes Lens chunks to the channel and skips the excluded
        sources (Search caps the list at 500); the caller still checks every
        hit against Lens state, so the cap only costs recall, never safety."""
        if not self.enabled:
            raise Unavailable("search internal key not configured")
        body: dict[str, Any] = {
            "user_id": user_id,
            "community_id": community_id,
            "query": query[:1000],
            "channel_ids": [channel_id],
            "k": k,
            "mode": "hybrid",
            "lens": {
                "channel_id": channel_id,
                "excluded_source_ids": list(dict.fromkeys(excluded_source_ids))[:500],
                "max_sensitivity": max_sensitivity,
            },
        }
        try:
            r = await send(self._http, "POST", "/internal/v1/retrieve", "search.retrieve", json=body)
        except NotFound as e:  # 401/403/404 from Search is a key or wiring problem
            raise Unavailable("search retrieve refused") from e
        d = r.json()
        return Retrieved(
            messages=list(d.get("evidence") or []),
            lens=list(d.get("lens_evidence") or []),
            ai_enabled=bool(d.get("ai_enabled", True)),
        )

    async def aclose(self) -> None:
        await self._http.aclose()


_LOCAL_HOSTS = {"localhost", "127.0.0.1", "::1", "localstack", "glitch-localstack", "host.docker.internal"}


class SnsPublisher:
    """Event-backbone envelope to the domain-events topic. LOCAL_ONLY: a
    non-LocalStack endpoint is refused (real AWS needs its own approved
    change, GL-ADR-006)."""

    def __init__(self, *, endpoint: str, region: str, topic_arn: str, access_key_id: str, secret: str) -> None:
        host = (urlparse(endpoint).hostname or "").lower() if endpoint else ""
        if endpoint and ("amazonaws.com" in host or host not in _LOCAL_HOSTS):
            raise ValueError("SNS_ENDPOINT must be LocalStack")
        self.enabled = bool(endpoint and topic_arn)
        self._endpoint, self._region, self._topic = endpoint, region, topic_arn
        self._ak, self._sk = access_key_id or "test", secret or "test"
        self._session = aioboto3.Session()

    async def publish(
        self,
        *,
        event_id: str,
        event_type: str,
        community_id: str,
        channel_id: str,
        occurred_at: datetime,
        payload: dict[str, Any],
        traceparent: str | None,
    ) -> None:
        envelope = {
            "event_id": event_id,
            "event_type": event_type,
            "schema_version": 1,
            "community_id": community_id,
            "channel_id": channel_id,
            "occurred_at": occurred_at.isoformat(),
            "payload": payload,
        }
        attrs: dict[str, dict[str, str]] = {
            "event_type": {"DataType": "String", "StringValue": event_type},
            "community_id": {"DataType": "String", "StringValue": community_id},
            "ce_specversion": {"DataType": "String", "StringValue": "1.0"},
            "ce_id": {"DataType": "String", "StringValue": event_id},
            "ce_source": {"DataType": "String", "StringValue": "/glitch/lens"},
            "ce_type": {"DataType": "String", "StringValue": f"glitch.{event_type}.v1"},
            "ce_time": {"DataType": "String", "StringValue": occurred_at.isoformat()},
        }
        if traceparent:
            attrs["traceparent"] = {"DataType": "String", "StringValue": traceparent}
        async with self._session.client(
            "sns",
            endpoint_url=self._endpoint,
            region_name=self._region,
            aws_access_key_id=self._ak,
            aws_secret_access_key=self._sk,
        ) as sns:
            await sns.publish(TopicArn=self._topic, Message=json.dumps(envelope), MessageAttributes=attrs)
