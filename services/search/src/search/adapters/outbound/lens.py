"""Lens internal client: chunks of one artifact version (LENS_INTERNAL_API_KEY)."""

from __future__ import annotations

from typing import Any

import httpx

from glitch_ai.clients.http import Unavailable
from glitch_ai.tracing import client_span, inject
from search.application.lens_indexer import Stale


class HttpLensChunks:
    def __init__(self, base_url: str, internal_key: str, *, timeout_s: float = 10.0) -> None:
        if not base_url or not internal_key:
            raise ValueError("LENS_INTERNAL_URL and LENS_INTERNAL_API_KEY are required")
        self._http = httpx.AsyncClient(
            base_url=base_url.rstrip("/"), timeout=timeout_s, headers={"X-Glitch-Internal-Key": internal_key}
        )

    async def chunks(self, artifact_id: str, version: int) -> dict[str, Any]:
        with client_span("lens.chunks", **{"http.request.method": "POST"}):
            try:
                r = await self._http.post(
                    "/internal/v1/artifacts/chunks",
                    json={"artifact_id": artifact_id, "artifact_version": version},
                    headers=dict(inject({})),
                )
            except httpx.HTTPError as e:
                raise Unavailable("lens.chunks") from e
        if r.status_code in (404, 409, 412):
            raise Stale()
        if r.status_code != 200:
            raise Unavailable(f"lens.chunks: {r.status_code}")
        body: dict[str, Any] = r.json()
        return body

    async def aclose(self) -> None:
        await self._http.aclose()
