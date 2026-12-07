"""Lens consumer (AI-9, contracts/events-lens.md): `lens.*` events → the
`glitch-lens-chunks` projection.

Events carry ids only. For `lens.artifact.ready` the text is read from Lens
(`POST /internal/v1/artifacts/chunks`); a 404 (purged) or 409/412
(superseded) means the event is stale, so it is acked and skipped. A replayed
or late event therefore never brings back purged content. Everything is
idempotent: chunk docs are keyed by artifact id (unique per version) and
deletes are by query.
"""

from __future__ import annotations

import logging
from collections.abc import Sequence
from typing import Any, Protocol

from glitch_ai.events.sqs import Received
from search.adapters.es.lens import LensChunkDoc, LensIndex

log = logging.getLogger("search.lens")

LENS_EVENTS = {"lens.artifact.ready", "lens.artifact.deleted", "lens.source.removed"}


class Stale(Exception):
    """The artifact was superseded or purged after the event was written."""


class LensChunks(Protocol):
    async def chunks(self, artifact_id: str, version: int) -> dict[str, Any]: ...


class LensIndexer:
    def __init__(self, index: LensIndex, lens: LensChunks) -> None:
        self.index = index
        self.lens = lens

    async def handle(self, batch: Sequence[Received]) -> set[str]:
        done: set[str] = set()
        for r in batch:
            env = r.envelope
            try:
                if env.event_type == "lens.artifact.ready":
                    await self._ready(env.payload, env.community_id or "")
                elif env.event_type == "lens.artifact.deleted":
                    await self._deleted(env.payload, env.community_id or "")
                elif env.event_type == "lens.source.removed":
                    await self._removed(env.payload, env.community_id or "")
                # Any other type on this queue is acknowledged and skipped.
                done.add(r.message_id)
            except Stale:
                done.add(r.message_id)
            except Exception as e:
                # Not acked: SQS redelivers, then the DLQ. No payload or text is logged.
                log.warning("lens event failed", extra={"event_type": env.event_type, "error": type(e).__name__})
        return done

    async def _ready(self, p: dict[str, Any], community_id: str) -> None:
        artifact_id = str(p["artifact_id"])
        version = int(p["artifact_version"])
        community = str(p.get("community_id") or community_id)
        body = await self.lens.chunks(artifact_id, version)
        if str(body.get("community_id")) != community or str(body.get("channel_id")) != str(p.get("channel_id")):
            raise Stale()  # never index under a scope the event did not name
        docs = [
            LensChunkDoc(
                artifact_id=artifact_id,
                artifact_version=version,
                ordinal=int(c["ordinal"]),
                source_id=str(body["source_id"]),
                source=str(body["source"]),
                community_id=community,
                channel_id=str(body["channel_id"]),
                sensitivity=str(body["sensitivity"]),
                anchor=str(c.get("anchor") or ""),
                path=str(body.get("path") or ""),
                commit=body.get("commit"),
                title=str(body.get("title") or ""),
                text=str(c["text"]),
            )
            for c in body.get("chunks", [])
        ]
        await self.index.upsert(docs)
        supersedes = [str(x) for x in p.get("supersedes") or []]
        await self.index.delete_by(community, "artifact_id", supersedes)

    async def _deleted(self, p: dict[str, Any], community_id: str) -> None:
        """A file removed upstream (GitHub sync): drop every chunk of those artifacts."""
        if not community_id:
            raise ValueError("lens.artifact.deleted without community_id")
        ids = [str(x) for x in p.get("artifact_ids") or []]
        if ids:
            await self.index.delete_by(community_id, "artifact_id", ids)

    async def _removed(self, p: dict[str, Any], community_id: str) -> None:
        if not community_id:
            raise ValueError("lens.source.removed without community_id")
        source_id = p.get("source_id")
        if source_id:
            await self.index.delete_by(community_id, "source_id", [str(source_id)])
        elif p.get("reason") in ("LENS_DISABLED", "AI_DISABLED") and p.get("channel_id"):
            await self.index.delete_by(community_id, "channel_id", [str(p["channel_id"])])
