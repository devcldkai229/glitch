"""GitHub sync (C2, plan §4.3, Q6): poll each binding every 10 minutes.

- The branch head is read with an ETag: unchanged → 304, nothing else is spent.
- A new head is diffed against the last synced commit (compare); a missing
  base or a diff too big walks the whole tree instead.
- Only text files that match the binding globs are read (≤ 1 MB each,
  ≤ 5 000 files and 50 MB per full walk). Secret-looking files, vendored
  trees and lock files are never read.
- Files removed upstream are deleted here and announced as
  `lens.artifact.deleted`; Search drops them.
- 401/404 from GitHub (app removed, repo gone, access lost, branch deleted)
  revokes the binding: serving stops and the purge runs (Q3).

R5: this role holds the GitHub App key, so it never runs a third-party
parser. Files are decoded as UTF-8 text with the built-in splitter only;
binary files are skipped. Installation tokens live in memory for one sync.
Logs carry bounded codes only, never paths, contents or tokens.
"""

from __future__ import annotations

import hashlib
import logging
import re
import time
from collections.abc import Sequence
from functools import lru_cache
from typing import Any, Protocol

from glitch_ai.clients.http import Unavailable
from glitch_ai.guard.budget import WorkloadBudget, WorkloadBudgetExceeded
from lens.adapters.outbound.github import GitHubRejected
from lens.adapters.postgres.store import Store
from lens.application.parsing import parse_text
from lens.domain.model import Binding, Parsed, ParseRejected, Segment, chunk
from lens.domain.secrets import has_hard_secret, redact
from lens.metrics import metrics

log = logging.getLogger("lens")

MAX_BLOB_BYTES = 1024 * 1024
MAX_FILES_PER_WALK = 5_000
MAX_BYTES_PER_WALK = 50 * 1024 * 1024
PARSER = "github-text@1"

_TEXT_EXT = frozenset(
    [
        ".md",
        ".markdown",
        ".mdx",
        ".txt",
        ".rst",
        ".adoc",
        ".py",
        ".pyi",
        ".go",
        ".ts",
        ".tsx",
        ".js",
        ".jsx",
        ".mjs",
        ".cjs",
        ".java",
        ".kt",
        ".kts",
        ".scala",
        ".rs",
        ".c",
        ".h",
        ".cc",
        ".cpp",
        ".hpp",
        ".cs",
        ".rb",
        ".php",
        ".swift",
        ".m",
        ".sql",
        ".graphql",
        ".proto",
        ".yaml",
        ".yml",
        ".json",
        ".toml",
        ".ini",
        ".cfg",
        ".conf",
        ".sh",
        ".bash",
        ".ps1",
        ".psm1",
        ".bat",
        ".html",
        ".htm",
        ".css",
        ".scss",
        ".vue",
        ".svelte",
        ".tf",
        ".hcl",
        ".gradle",
        ".xml",
        ".csv",
        ".lua",
        ".dart",
        ".ex",
        ".exs",
        ".erl",
        ".r",
        ".jl",
        ".zig",
        ".nim",
        ".ml",
        ".hs",
        ".clj",
        ".el",
        ".vim",
        ".dockerfile",
    ]
)
_TEXT_NAMES = frozenset({"dockerfile", "makefile", "readme", "license", "changelog", "codeowners", "justfile"})
_SKIP_DIRS = ("node_modules/", "vendor/", ".git/", "dist/", "build/", "target/", ".venv/", "__pycache__/")
_SKIP_NAMES = frozenset(
    {"package-lock.json", "pnpm-lock.yaml", "yarn.lock", "uv.lock", "poetry.lock", "go.sum", "cargo.lock"}
)
# Never read: secrets committed by mistake must not become searchable.
_SECRETS = re.compile(
    r"(^|/)(\.env(\..*)?|.*\.(pem|key|p12|pfx|jks|keystore|tfstate|tfvars)|id_(rsa|dsa|ecdsa|ed25519)(\.pub)?|"
    r"credentials(\..*)?|\.npmrc|\.pypirc|\.netrc|\.git-credentials|\.htpasswd|\.dockercfg|\.docker/config\.json|"
    r".*service[-_]?account.*\.json|.*\.kubeconfig|kubeconfig|secrets?\.(ya?ml|json|toml))$",
    re.IGNORECASE,
)


@lru_cache(maxsize=256)
def _glob_re(glob: str) -> re.Pattern[str]:
    """`**` crosses directories, `*` and `?` do not, `{a,b}` and `[..]` as usual."""
    out, i = [], 0
    while i < len(glob):
        ch = glob[i]
        if glob.startswith("**/", i):
            out.append("(?:.*/)?")
            i += 3
            continue
        if glob.startswith("**", i):
            out.append(".*")
            i += 2
            continue
        if ch == "*":
            out.append("[^/]*")
        elif ch == "?":
            out.append("[^/]")
        elif ch == "{":
            end = glob.find("}", i)
            if end < 0:
                out.append(re.escape(ch))
            else:
                out.append("(?:" + "|".join(re.escape(x) for x in glob[i + 1 : end].split(",")) + ")")
                i = end
        elif ch == "[":
            end = glob.find("]", i)
            if end < 0:
                out.append(re.escape(ch))
            else:
                body = glob[i + 1 : end]
                out.append("[" + ("^" + body[1:] if body.startswith("!") else body).replace("\\", "\\\\") + "]")
                i = end
        else:
            out.append(re.escape(ch))
        i += 1
    return re.compile("^" + "".join(out) + "$")


def wanted(path: str, globs: Sequence[str]) -> bool:
    """A file sync may read: matches a glob (none = all), text, not secret, not vendored."""
    low = path.lower()
    name = low.rsplit("/", 1)[-1]
    if _SECRETS.search(low) or name in _SKIP_NAMES:
        return False
    if any(low.startswith(d) or f"/{d}" in low for d in _SKIP_DIRS):
        return False
    ext = "." + name.rsplit(".", 1)[-1] if "." in name else ""
    if ext not in _TEXT_EXT and name.split(".")[0] not in _TEXT_NAMES:
        return False
    return not globs or any(_glob_re(g).match(path) for g in globs)


def _redacted(parsed: Parsed) -> Parsed:
    """Generic secret assignments and URL passwords become [REDACTED]."""
    segments = tuple(Segment(seg.anchor, redact(seg.text)[0]) for seg in parsed.segments)
    return Parsed(parsed.parser, segments, parsed.ocr_units)


class GitHubApi(Protocol):
    async def installation_token(self, installation_id: int, repo_id: int) -> str: ...

    async def head_commit(
        self, token: str, repo_id: int, branch: str, etag: str | None
    ) -> tuple[str | None, str | None]: ...

    async def tree(self, token: str, repo_id: int, sha: str) -> tuple[list[dict[str, Any]], bool]: ...

    async def compare(self, token: str, repo_id: int, base: str, head: str) -> list[dict[str, Any]] | None: ...

    async def blob(self, token: str, repo_id: int, sha: str, max_bytes: int) -> bytes: ...


class _SourceGone(Exception):
    """The binding was removed during the sync; stop quietly."""


class _Spend:
    """lens.sync budget: one unit per GitHub request, per installation and hour."""

    def __init__(self, budget: WorkloadBudget, installation_id: int) -> None:
        self.budget, self.scope = budget, str(installation_id)

    async def __call__(self, units: int = 1) -> None:
        r = await self.budget.reserve(self.scope, units)
        await self.budget.commit(r, units)


class GuestVisibility(Protocol):
    async def guest_visible(self, pairs: Any) -> set[str]: ...


class GithubSync:
    def __init__(
        self,
        *,
        store: Store,
        github: GitHubApi,
        budget: WorkloadBudget,
        every_s: int,
        visibility: GuestVisibility | None = None,
    ) -> None:
        self.store, self.github, self.budget, self.every_s = store, github, budget, every_s
        self.visibility = visibility

    async def _now_guest_visible(self, b: Binding) -> bool:
        if self.visibility is None:
            return False
        return b.channel_id in await self.visibility.guest_visible([(b.channel_id, b.community_id)])

    async def run_once(self, limit: int = 4) -> int:
        due = await self.store.due_github_sources(limit, self.every_s)
        for b in due:
            outcome = "error"
            try:
                # Q2 holds for the life of the binding, not only at bind time: a
                # private repo in a channel that became guest-visible is revoked
                # (stops serving now, purged within 5 minutes).
                if b.private and await self._now_guest_visible(b):
                    await self.store.remove_source(b.id, "REVOKED")
                    metrics.sync.labels("GITHUB", "revoked").inc()
                    continue
                outcome = await self._sync(b)
            except _SourceGone:
                outcome = "removed"
            except WorkloadBudgetExceeded as e:
                outcome = "budget"
                metrics.budget_refusals.labels("lens.sync").inc()
                await self.store.defer_source(b.id, float(e.retry_after_s), "budget_exceeded")
            except GitHubRejected as e:
                if e.code in ("not_found", "installation_gone"):
                    outcome = "revoked"
                    await self.store.remove_source(b.id, "REVOKED")
                else:
                    await self.store.set_source_state(b.id, "ERROR", f"github_{e.code}"[:40])
            except Unavailable:
                outcome = "unavailable"
                metrics.dependency_errors.labels("github").inc()
                await self.store.defer_source(b.id, 120.0, "github_unavailable")
            except Exception as e:
                log.warning("github sync failed", extra={"error": type(e).__name__})
                await self.store.defer_source(b.id, 300.0, "sync_error")
            metrics.sync.labels("GITHUB", outcome).inc()
        metrics.worker_last.labels("sync").set(time.time())
        return len(due)

    async def _sync(self, b: Binding) -> str:
        spend = _Spend(self.budget, b.installation_id)
        await spend()
        token = await self.github.installation_token(b.installation_id, b.repo_id)
        await spend()
        sha, etag = await self.github.head_commit(token, b.repo_id, b.branch, b.etag if b.last_synced_ref else None)
        if sha is None or sha == b.last_synced_ref:
            await self.store.mark_synced(b.id, b.last_synced_ref or "", etag)
            return "unchanged"
        changes: list[dict[str, Any]] | None = None
        if b.last_synced_ref:
            await spend()
            try:
                changes = await self.github.compare(token, b.repo_id, b.last_synced_ref, sha)
            except GitHubRejected as e:
                if e.code == "not_found":
                    raise
                changes = None  # force-pushed history: walk the tree
        if changes is None:
            await self._walk(b, token, sha, spend)
        else:
            await self._apply(b, token, sha, changes, spend)
        await self.store.mark_synced(b.id, sha, etag)
        return "synced"

    async def _walk(self, b: Binding, token: str, sha: str, spend: _Spend) -> None:
        await spend()
        blobs, _ = await self.github.tree(token, b.repo_id, sha)
        keep: list[dict[str, Any]] = []
        total = 0
        for f in blobs:
            if not wanted(f["path"], b.path_globs) or f["size"] > MAX_BLOB_BYTES:
                continue
            if len(keep) >= MAX_FILES_PER_WALK or total + f["size"] > MAX_BYTES_PER_WALK:
                metrics.sync_files.labels("GITHUB", "over_limit").inc()
                break
            keep.append(f)
            total += f["size"]
        active = await self.store.active_paths(b.id)
        gone = sorted(set(active) - {f["path"] for f in keep})
        if gone:
            await self.store.delete_artifact_paths(b.id, gone)
            metrics.sync_files.labels("GITHUB", "deleted").inc(len(gone))
        for f in keep:
            await self._file(b, token, sha, f["path"], f["sha"], spend)

    async def _apply(self, b: Binding, token: str, sha: str, changes: list[dict[str, Any]], spend: _Spend) -> None:
        gone: list[str] = []
        upserts: list[dict[str, Any]] = []
        for c in changes:
            if c["status"] == "removed":
                gone.append(c["path"])
                continue
            if c.get("previous_path"):
                gone.append(str(c["previous_path"]))
            if wanted(c["path"], b.path_globs) and c["sha"]:
                upserts.append(c)
            else:
                gone.append(c["path"])  # no longer matches (or became binary): drop the old version
        if gone:
            active = await self.store.active_paths(b.id)
            drop = sorted({p for p in gone if p in active})
            if drop:
                await self.store.delete_artifact_paths(b.id, drop)
                metrics.sync_files.labels("GITHUB", "deleted").inc(len(drop))
        for c in upserts[:MAX_FILES_PER_WALK]:
            await self._file(b, token, sha, c["path"], c["sha"], spend)

    async def _file(self, b: Binding, token: str, commit: str, path: str, blob_sha: str, spend: _Spend) -> None:
        await spend()
        try:
            data = await self.github.blob(token, b.repo_id, blob_sha, MAX_BLOB_BYTES)
        except GitHubRejected as e:
            if e.code == "not_found":
                raise
            metrics.sync_files.labels("GITHUB", "skipped").inc()
            return
        try:
            parsed = parse_text(data)
        except ParseRejected:
            metrics.sync_files.labels("GITHUB", "binary").inc()
            return
        if any(has_hard_secret(seg.text) for seg in parsed.segments):
            # A committed credential: never index the file, and drop any older version.
            metrics.sync_files.labels("GITHUB", "secret").inc()
            await self.store.delete_artifact_paths(b.id, [path])
            return
        parsed = _redacted(parsed)
        chunks = chunk(parsed.segments)
        if not chunks:
            return
        saved = await self.store.save_artifact(
            source_id=b.id,
            path=path,
            content_sha256=hashlib.sha256(data).digest(),
            parser=PARSER,
            title=path.rsplit("/", 1)[-1][:300],
            commit_sha=commit,
            chunks=chunks,
        )
        if saved is None:
            raise _SourceGone()
        metrics.sync_files.labels("GITHUB", "indexed" if saved.created else "unchanged").inc()
