"""Lens domain: states, limits and chunking (GL-ADR-066). No I/O here."""

from __future__ import annotations

from collections.abc import Iterable, Sequence
from dataclasses import dataclass
from typing import Literal

# Shown on the consent screen; a PUT with another value answers consent_outdated.
CONSENT_VERSION = "lens-consent-2026-12-07"

SourceKind = Literal["ATTACHMENT", "GITHUB", "URL"]
Sensitivity = Literal["PUBLIC", "PRIVATE"]
RemoveReason = Literal["UNBOUND", "LENS_DISABLED", "AI_DISABLED", "REVOKED", "ASSET_DELETED"]

# Serving stops at once for these; the purge removes their artifacts.
SERVING_STATES = frozenset({"ACTIVE", "SYNCING", "DEFERRED"})

# R5 parse limits (plan §4).
MAX_FILE_BYTES = 25 * 1024 * 1024
MAX_PDF_PAGES = 300
MAX_XLSX_CELLS = 100_000
MAX_UNZIPPED_BYTES = 100 * 1024 * 1024
MAX_ZIP_RATIO = 100  # compressed → uncompressed; above it is treated as a bomb
MAX_ZIP_MEMBERS = 5_000
MAX_TEXT_CHARS = 2_000_000  # extracted text kept per file
MAX_CHUNKS_PER_ARTIFACT = 2_000

CHUNK_TARGET_CHARS = 1_200
CHUNK_MAX_BYTES = 4_096  # lens.artifact_chunks CHECK


class ParseRejected(Exception):
    """The file cannot be parsed safely or usefully; `code` is a bounded label."""

    def __init__(self, code: str) -> None:
        super().__init__(code)
        self.code = code


@dataclass(frozen=True)
class Segment:
    """Extracted text with where it came from: `p.4`, `Sheet1!A1:D20`, a heading."""

    anchor: str
    text: str


@dataclass(frozen=True)
class Parsed:
    parser: str  # e.g. "pypdf@1"; stored with the artifact
    segments: tuple[Segment, ...]
    ocr_units: int = 0  # pages or images that went through OCR


@dataclass(frozen=True)
class Chunk:
    ordinal: int
    anchor: str
    text: str


def _fit(text: str, max_bytes: int) -> str:
    """Trim to a UTF-8 byte budget without cutting a character."""
    b = text.encode("utf-8")
    if len(b) <= max_bytes:
        return text
    return b[:max_bytes].decode("utf-8", errors="ignore")


def _pieces(text: str, target: int) -> Iterable[str]:
    """Split on blank lines, then lines, then hard cuts, aiming at `target` chars."""
    buf: list[str] = []
    size = 0
    for raw in text.replace("\r\n", "\n").split("\n\n"):
        para = raw.strip()
        if not para:
            continue
        parts = [para] if len(para) <= target else para.split("\n")
        for whole in parts:
            part = whole
            while len(part) > target:
                if buf:
                    yield "\n\n".join(buf)
                    buf, size = [], 0
                yield part[:target]
                part = part[target:]
            if size + len(part) > target and buf:
                yield "\n\n".join(buf)
                buf, size = [], 0
            buf.append(part)
            size += len(part) + 2
    if buf:
        yield "\n\n".join(buf)


def chunk(segments: Sequence[Segment], *, target: int = CHUNK_TARGET_CHARS) -> list[Chunk]:
    """Chunks never cross an anchor, so every citation points to one place."""
    out: list[Chunk] = []
    for seg in segments:
        for piece in _pieces(seg.text, target):
            text = _fit(piece, CHUNK_MAX_BYTES).strip()
            if not text:
                continue
            if len(out) >= MAX_CHUNKS_PER_ARTIFACT:
                return out
            out.append(Chunk(ordinal=len(out), anchor=_fit(seg.anchor, 200), text=text))
    return out


@dataclass(frozen=True)
class Binding:
    """A GitHub source as the sync worker sees it (no credential in here)."""

    id: str
    channel_id: str
    community_id: str
    installation_id: int
    repo_id: int
    branch: str
    path_globs: tuple[str, ...]
    last_synced_ref: str | None
    etag: str | None
    private: bool = False  # Q2: re-checked against guest visibility on every pass


def sensitivity_for_attachment(guest_visible: bool) -> Sensitivity:
    """Q4: a file posted where guests can read it is public; anywhere else private."""
    return "PUBLIC" if guest_visible else "PRIVATE"


def model_scope(sensitivities: Iterable[str], cloud_for_private: bool) -> str:
    """Q4 routing: any private evidence keeps the model local unless the channel granted cloud."""
    private = any(s == "PRIVATE" for s in sensitivities)
    if not private:
        return "cloud"
    return "cloud_private" if cloud_for_private else "local"
