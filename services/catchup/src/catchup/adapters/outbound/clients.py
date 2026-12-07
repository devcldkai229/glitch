"""Outbound adapters Catch-up adds on top of glitch_ai:

- Messaging #32 read states of one user (read key);
- SNS (LocalStack only): outbox relay of `catchup.digest_ready`.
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

from glitch_ai.clients.errors import AuthorityUnavailable, InvalidRequest


@dataclass(frozen=True)
class ReadState:
    channel_id: str
    last_seq: int
    last_read_seq: int


class ReadStates:
    def __init__(self, base_url: str, internal_key: str, *, timeout_s: float = 3.0) -> None:
        if not base_url or not internal_key:
            raise ValueError("messaging URL and internal key are required")
        self._http = httpx.AsyncClient(
            base_url=base_url.rstrip("/"), timeout=timeout_s, headers={"X-Glitch-Internal-Key": internal_key}
        )

    async def read_states(self, user_id: str, channel_ids: Sequence[str]) -> list[ReadState]:
        uniq = list(dict.fromkeys(channel_ids))
        out: list[ReadState] = []
        for i in range(0, len(uniq), 500):
            try:
                r = await self._http.post(
                    f"/internal/v1/users/{user_id}/read-states", json={"channel_ids": uniq[i : i + 500]}
                )
            except httpx.HTTPError as e:
                raise AuthorityUnavailable("messaging unreachable") from e
            if r.status_code == 400:
                raise InvalidRequest("messaging rejected request")
            if r.status_code != 200:
                raise AuthorityUnavailable(f"messaging http {r.status_code}")
            for it in r.json().get("items", []):
                out.append(
                    ReadState(
                        channel_id=str(it["channel_id"]),
                        last_seq=int(it.get("last_seq") or 0),
                        last_read_seq=int(it.get("last_read_seq") or 0),
                    )
                )
        return out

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
        occurred_at: datetime,
        payload: dict[str, Any],
        traceparent: str | None,
    ) -> None:
        envelope = {
            "event_id": event_id,
            "event_type": event_type,
            "schema_version": 1,
            "community_id": community_id,
            "channel_id": "",
            "occurred_at": occurred_at.isoformat(),
            "payload": payload,
        }
        attrs: dict[str, dict[str, str]] = {
            "event_type": {"DataType": "String", "StringValue": event_type},
            "community_id": {"DataType": "String", "StringValue": community_id},
            "ce_specversion": {"DataType": "String", "StringValue": "1.0"},
            "ce_id": {"DataType": "String", "StringValue": event_id},
            "ce_source": {"DataType": "String", "StringValue": "/glitch/catchup"},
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
