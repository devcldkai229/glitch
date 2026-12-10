"""In-memory fakes of the Lens ports (no Postgres, no network)."""

from __future__ import annotations

import uuid
from collections.abc import Sequence
from dataclasses import dataclass, field, replace
from typing import Any

from glitch_ai.clients.community import ChannelDecision, ChannelDirectory
from glitch_ai.clients.http import NotFound
from lens.adapters.outbound.clients import Attachment, AttachmentPage, Download, ScanPending
from lens.adapters.postgres.store import AuditEvent, ChannelSettings, NotFoundError, Source, VersionConflict
from lens.domain.model import SERVING_STATES, Chunk


def uid() -> str:
    return str(uuid.uuid4())


@dataclass
class FakeCommunity:
    """readers/managers: {(user, channel)}; channel → community; AI flags."""

    community_of: dict[str, str] = field(default_factory=dict)
    readers: set[tuple[str, str]] = field(default_factory=set)
    managers: set[tuple[str, str]] = field(default_factory=set)
    ai_enabled: bool = True
    ai_off_channels: set[str] = field(default_factory=set)
    down: bool = False

    async def check(self, user_id: str, channel_id: str, need: Any = ()) -> ChannelDecision:
        if self.down:
            from glitch_ai.clients.errors import AuthorityUnavailable

            raise AuthorityUnavailable("community down")
        pool = self.managers if "MANAGE_CHANNELS" in need else self.readers
        ok = (user_id, channel_id) in pool
        return ChannelDecision(allowed=ok, community_id=self.community_of.get(channel_id, ""), channel_type="TEXT")

    async def list_channels(self, community_id: str) -> ChannelDirectory:
        chans = tuple((c, "ACTIVE") for c, k in self.community_of.items() if k == community_id)
        return ChannelDirectory("ACTIVE", chans, self.ai_enabled, frozenset(self.ai_off_channels))


@dataclass
class FakeVisibility:
    visible: set[str] = field(default_factory=set)

    async def guest_visible(self, pairs: Sequence[tuple[str, str]]) -> set[str]:
        return {c for c, _ in pairs if c in self.visible}


class FakeUsage:
    def __init__(self, used: int = 0) -> None:
        self.n = used

    async def used(self, scope: str) -> int:
        return self.n


@dataclass
class _Src:
    s: Source
    asset: str


class FakeStore:
    def __init__(self) -> None:
        self.settings: dict[str, ChannelSettings] = {}
        self.sources: dict[str, _Src] = {}
        self.removed: list[tuple[str, str]] = []
        self.jobs: list[dict[str, Any]] = []
        self.artifacts: list[dict[str, Any]] = []
        self.channel_disabled: list[tuple[str, str]] = []
        self.states: dict[str, tuple[str, str | None]] = {}
        self.scan: dict[str, int] = {}
        self.github: dict[str, dict[str, Any]] = {}
        self.retries: list[tuple[str, float]] = []
        self.nudged: list[str] = []
        self.community_nudged: list[str] = []
        self.rechecked: list[str] = []
        self.message_of: dict[str, str] = {}  # source id → message id
        self.audit: list[tuple[str, AuditEvent]] = []  # (channel id, event)
        self.audit_actors: list[tuple[str, str | None]] = []

    async def ping(self) -> bool:
        return True

    async def get_settings(self, channel_id: str) -> ChannelSettings | None:
        return self.settings.get(channel_id)

    async def put_settings(self, **kw: Any) -> tuple[ChannelSettings, bool]:
        prev = self.settings.get(kw["channel_id"])
        if prev is None:
            if kw["if_match"] not in (None, 0):
                raise VersionConflict()
            s = ChannelSettings(
                kw["channel_id"],
                kw["community_id"],
                kw["lens_enabled"],
                kw["cloud_for_private"],
                kw["consent_version"],
                1,
            )
            self.settings[s.channel_id] = s
            return s, False
        if kw["if_match"] != prev.version:
            raise VersionConflict()
        s = replace(
            prev,
            lens_enabled=kw["lens_enabled"],
            cloud_for_private=kw["cloud_for_private"],
            consent_version=kw["consent_version"],
            version=prev.version + 1,
        )
        self.settings[s.channel_id] = s
        if prev.lens_enabled and not s.lens_enabled:
            for x in self.sources.values():
                if x.s.channel_id == s.channel_id:
                    x.s = replace(x.s, state="REMOVING")
        return s, prev.lens_enabled

    async def source_counts(self, channel_id: str) -> dict[str, int]:
        out: dict[str, int] = {}
        for x in self.sources.values():
            if x.s.channel_id == channel_id and x.s.state != "REMOVING":
                out[x.s.kind] = out.get(x.s.kind, 0) + 1
        return out

    def add_source(
        self,
        channel_id: str,
        community_id: str,
        *,
        kind: str = "ATTACHMENT",
        granted_by: str | None = None,
        state: str = "ACTIVE",
        asset: str = "",
    ) -> str:
        sid = uid()
        self.sources[sid] = _Src(
            Source(
                sid,
                channel_id,
                community_id,
                kind,
                asset or sid,
                "spec.pdf",
                state,
                "PRIVATE",
                0,
                None,
                None,
                granted_by,
            ),
            asset or sid,
        )
        return sid

    async def add_github_source(self, **kw: Any) -> Source | None:
        ref = f"{kw['repo_id']}@{kw['branch']}"
        if any(x.asset == ref and x.s.channel_id == kw["channel_id"] for x in self.sources.values()):
            return None
        sid = self.add_source(
            kw["channel_id"], kw["community_id"], kind="GITHUB", granted_by=kw["granted_by"], state="PENDING", asset=ref
        )
        self.sources[sid].s = replace(self.sources[sid].s, sensitivity=kw["sensitivity"], title=kw["repo_full_name"])
        self.github[sid] = dict(kw)
        return self.sources[sid].s

    async def list_sources(self, channel_id: str, after: str | None, limit: int) -> list[Source]:
        rows = sorted(
            (x.s for x in self.sources.values() if x.s.channel_id == channel_id and x.s.state != "REMOVING"),
            key=lambda s: s.id,
        )
        if after:
            rows = [r for r in rows if r.id > after]
        return rows[:limit]

    async def get_source(self, source_id: str) -> Source | None:
        x = self.sources.get(source_id)
        return x.s if x else None

    async def remove_source(self, source_id: str, reason: str, actor: str | None = None) -> bool:
        x = self.sources.get(source_id)
        if x is None or x.s.state == "REMOVING":
            return False
        x.s = replace(x.s, state="REMOVING")
        self.removed.append((source_id, reason))
        self.audit_actors.append(("SOURCE_REMOVED", actor))
        return True

    async def schedule_source(self, source_id: str, actor: str | None = None) -> None:
        self.audit_actors.append(("SYNC_REQUESTED", actor))

    async def list_audit(self, channel_id: str, before: str | None, limit: int) -> list[AuditEvent]:
        rows = sorted((e for ch, e in self.audit if ch == channel_id), key=lambda e: e.id, reverse=True)
        return [e for e in rows if before is None or e.id < before][:limit]

    async def set_source_state(self, source_id: str, state: str, error_code: str | None = None) -> None:
        self.states[source_id] = (state, error_code)
        x = self.sources.get(source_id)
        if x and x.s.state != "REMOVING":
            x.s = replace(x.s, state=state, error_code=error_code)

    async def artifact_chunks(self, artifact_id: str, version: int) -> tuple[dict[str, Any], list[Chunk]]:
        for a in self.artifacts:
            if a["artifact_id"] == artifact_id:
                src = self.sources[a["source_id"]].s
                if src.state not in SERVING_STATES:
                    raise NotFoundError()
                if a["version"] != version:
                    raise VersionConflict()
                return {"artifact_id": artifact_id, "artifact_version": version}, list(a["chunks"])
        raise NotFoundError()

    # worker side
    async def channels_to_scan(self, limit: int, every_s: int) -> list[tuple[str, str, int]]:
        return [(c, s.community_id, self.scan.get(c, 0)) for c, s in self.settings.items() if s.lens_enabled][:limit]

    async def advance_scan(self, channel_id: str, after_seq: int, *, more: bool) -> None:
        self.scan[channel_id] = max(self.scan.get(channel_id, 0), after_seq)

    async def add_attachment_source(self, **kw: Any) -> bool:
        if any(x.asset == kw["asset_id"] and x.s.channel_id == kw["channel_id"] for x in self.sources.values()):
            return False
        sid = self.add_source(kw["channel_id"], kw["community_id"], state="PENDING", asset=kw["asset_id"])
        self.sources[sid].s = replace(self.sources[sid].s, sensitivity=kw["sensitivity"], title=kw["title"])
        self.jobs.append({"source_id": sid, "asset_id": kw["asset_id"]})
        if kw.get("message_id"):
            self.message_of[sid] = kw["message_id"]
        return True

    async def retry_scans(self, channel_ids: Sequence[str], seconds: float) -> int:
        self.retries.extend((c, seconds) for c in channel_ids)
        return len(channel_ids)

    async def discovery_lag(self) -> float:
        return 0.0

    async def nudge_scans(self, channel_ids: Sequence[str]) -> int:
        self.nudged.extend(channel_ids)
        return len(channel_ids)

    async def nudge_community_scans(self, community_ids: Sequence[str]) -> int:
        self.community_nudged.extend(community_ids)
        return len(community_ids)

    async def recheck_channel_attachments(self, channel_ids: Sequence[str]) -> int:
        self.rechecked.extend(channel_ids)
        return len(channel_ids)

    async def remove_message_sources(self, message_ids: Sequence[str]) -> int:
        n = 0
        for sid, mid in self.message_of.items():
            if mid in message_ids and await self.remove_source(sid, "ASSET_DELETED"):
                n += 1
        return n

    async def disable_channel(self, channel_id: str, reason: str = "AI_DISABLED") -> int:
        self.channel_disabled.append((channel_id, reason))
        return 0

    async def disable_community(self, community_id: str, reason: str = "AI_DISABLED") -> int:
        self.channel_disabled.append((community_id, reason))
        return 0

    async def save_artifact(self, **kw: Any) -> Any:
        self.artifacts.append(
            {"artifact_id": uid(), "source_id": kw["source_id"], "version": 1, "chunks": kw["chunks"], **kw}
        )
        x = self.sources[kw["source_id"]]
        x.s = replace(x.s, state="ACTIVE")
        return None

    async def finish_job(self, job_id: Any, state: str, error_code: str | None = None) -> None:
        self.states[f"job:{job_id}"] = (state, error_code)

    async def defer_job(self, job_id: Any, seconds: float, error_code: str) -> None:
        self.states[f"job:{job_id}"] = ("DEFERRED", error_code)


class FakeFiles:
    def __init__(self) -> None:
        self.pages: list[AttachmentPage] = []
        self.objects: dict[str, tuple[bytes, str, str]] = {}  # asset → (data, content_type, filename)
        self.pending: set[str] = set()
        self.fetches = 0

    async def attachments(self, channel_id: str, after_seq: int, limit: int = 100) -> AttachmentPage:
        return self.pages.pop(0) if self.pages else AttachmentPage([], None)

    async def download_url(self, channel_id: str, asset_id: str) -> Download:
        if asset_id in self.pending:
            raise ScanPending(asset_id)
        if asset_id not in self.objects:
            raise NotFound("asset")
        data, ct, name = self.objects[asset_id]
        return Download(url=f"mem://{asset_id}", content_type=ct, filename=name, size=len(data))

    async def fetch(self, d: Download, max_bytes: int = 0) -> bytes:
        self.fetches += 1
        return self.objects[d.url.removeprefix("mem://")][0]


def attachment(
    asset_id: str, seq: int, name: str = "spec.txt", ct: str = "text/plain", state: str = "CLEAN"
) -> Attachment:
    return Attachment(asset_id, uid(), seq, name, ct, 10, state)
