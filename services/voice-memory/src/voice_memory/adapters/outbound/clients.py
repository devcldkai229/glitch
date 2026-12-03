"""Outbound clients Voice Memory owns (Media rosters/capture are the shared
`glitch_ai.clients.media`).

- Identity `POST /internal/users/resolve-batch`: participant display names,
  used only inside prompts and the participant's own report view.
- Search `POST /internal/v1/retrieve`: connected knowledge for Ask (AI-11
  stage E). Search applies both ACL layers for `user_id`; the evidence is
  shown to that user only.
- SNS (LocalStack only): outbox relay of `voice_memory.*` domain events.
"""

from __future__ import annotations

import json
import logging
from dataclasses import dataclass
from datetime import datetime
from typing import Any
from urllib.parse import urlparse

import aioboto3
import httpx

from glitch_ai.clients.http import send

log = logging.getLogger("voice_memory.clients")


class IdentityNames:
    def __init__(self, base_url: str, internal_key: str, *, timeout_s: float = 3.0) -> None:
        self._http = httpx.AsyncClient(
            base_url=base_url.rstrip("/"), timeout=timeout_s, headers={"X-Glitch-Internal-Key": internal_key}
        )

    async def names(self, user_ids: list[str]) -> dict[str, str]:
        """user id -> display name (or handle); unknown ids are left out."""
        if not user_ids:
            return {}
        try:
            resp = await send(
                self._http,
                "POST",
                "/internal/users/resolve-batch",
                "identity.resolve_batch",
                json={"user_ids": user_ids[:200]},
            )
        except Exception:
            log.warning("display names unavailable")
            return {}
        d = resp.json()
        items = d.get("items") if isinstance(d, dict) else d
        out: dict[str, str] = {}
        for it in items or []:
            if isinstance(it, dict) and it.get("found"):
                name = str(it.get("display_name") or it.get("handle") or "").strip()
                if name:
                    out[str(it["id"])] = name[:40]
        return out

    async def aclose(self) -> None:
        await self._http.aclose()


@dataclass(frozen=True)
class Evidence:
    id: str
    channel_id: str
    message_ids: tuple[str, ...]
    text: str
    created_at: str | None


class SearchRetrieve:
    def __init__(self, base_url: str, internal_key: str, *, timeout_s: float = 6.0) -> None:
        self.enabled = bool(internal_key)
        self._http = httpx.AsyncClient(
            base_url=base_url.rstrip("/"), timeout=timeout_s, headers={"X-Glitch-Internal-Key": internal_key}
        )

    async def retrieve(
        self, user_id: str, community_id: str, query: str, *, channel_ids: list[str] | None = None, k: int = 6
    ) -> list[Evidence]:
        if not self.enabled:
            return []
        body: dict[str, Any] = {"user_id": user_id, "community_id": community_id, "query": query, "k": k}
        if channel_ids:
            body["channel_ids"] = channel_ids
        resp = await send(self._http, "POST", "/internal/v1/retrieve", "search.retrieve", json=body)
        d = resp.json()
        if not d.get("ai_enabled", True):
            return []
        return [
            Evidence(
                id=str(e.get("id")),
                channel_id=str(e.get("channel_id")),
                message_ids=tuple(str(m) for m in e.get("message_ids") or []),
                text=str(e.get("text") or "")[:1200],
                created_at=e.get("created_at"),
            )
            for e in d.get("evidence") or []
        ]

    async def aclose(self) -> None:
        await self._http.aclose()


_LOCAL_HOSTS = {"localhost", "127.0.0.1", "::1", "localstack", "glitch-localstack", "host.docker.internal"}


class SnsPublisher:
    """Event-backbone envelope to the domain-events topic. LOCAL_ONLY: a
    non-LocalStack endpoint is refused (publishing to real AWS needs its own
    approved change, GL-ADR-006)."""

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
            # CloudEvents binary mode (GL-ADR-051); the body is the envelope.
            "ce_specversion": {"DataType": "String", "StringValue": "1.0"},
            "ce_id": {"DataType": "String", "StringValue": event_id},
            "ce_source": {"DataType": "String", "StringValue": "/glitch/voice-memory"},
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
