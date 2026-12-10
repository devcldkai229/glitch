"""C2: GitHub sync against a fake GitHub (no network). ETag 304, first walk,
compare, deletes, revoke on 401/404, budget, filters (globs, secrets, binary)."""

from __future__ import annotations

from collections.abc import Sequence
from typing import Any

import fakeredis.aioredis
import pytest

from glitch_ai.clients.http import Unavailable
from glitch_ai.guard.budget import WorkloadBudget, WorkloadLimit
from lens.adapters.outbound.github import GitHubRejected
from lens.adapters.postgres.store import SavedArtifact
from lens.application.sync import GithubSync, wanted
from lens.domain.model import Binding


class Repo:
    """A tiny git: commits are {path: (blob_sha, bytes)}."""

    def __init__(self) -> None:
        self.commits: dict[str, dict[str, tuple[str, bytes]]] = {}
        self.head = ""
        self.gone = False
        self.token_gone = False
        self.down = False
        self.calls: list[str] = []
        self.compare_too_big = False

    def commit(self, sha: str, files: dict[str, bytes]) -> None:
        self.commits[sha] = {p: (f"blob-{p}-{hash(d) & 0xFFFF}", d) for p, d in files.items()}
        self.head = sha

    async def installation_token(self, installation_id: int, repo_id: int) -> str:
        self.calls.append("token")
        if self.token_gone:
            raise GitHubRejected("installation_gone", 404)
        return "ghs_mem"

    async def head_commit(
        self, token: str, repo_id: int, branch: str, etag: str | None
    ) -> tuple[str | None, str | None]:
        self.calls.append("head")
        if self.down:
            raise Unavailable("github")
        if self.gone:
            raise GitHubRejected("not_found", 404)
        tag = f'"{self.head}"'
        return (None, etag) if etag == tag else (self.head, tag)

    async def tree(self, token: str, repo_id: int, sha: str) -> tuple[list[dict[str, Any]], bool]:
        self.calls.append("tree")
        return [{"path": p, "sha": b, "size": len(d)} for p, (b, d) in self.commits[sha].items()], False

    async def compare(self, token: str, repo_id: int, base: str, head: str) -> list[dict[str, Any]] | None:
        self.calls.append("compare")
        if self.compare_too_big:
            return None
        old, new = self.commits[base], self.commits[head]
        out = [{"path": p, "sha": "", "status": "removed", "previous_path": None} for p in old if p not in new]
        out += [
            {"path": p, "sha": b, "status": "added" if p not in old else "modified", "previous_path": None}
            for p, (b, _) in new.items()
            if old.get(p, ("",))[0] != b
        ]
        return out

    async def blob(self, token: str, repo_id: int, sha: str, max_bytes: int) -> bytes:
        self.calls.append("blob")
        for files in self.commits.values():
            for b, d in files.values():
                if b == sha:
                    if len(d) > max_bytes:
                        raise GitHubRejected("too_large")
                    return d
        raise GitHubRejected("not_found", 404)


class Store:
    def __init__(self, b: Binding) -> None:
        self.b = b
        self.active: dict[str, tuple[str, bytes]] = {}  # path → (artifact id, sha256)
        self.deleted: list[list[str]] = []
        self.synced: list[tuple[str, str | None]] = []
        self.removed: list[str] = []
        self.deferred: list[str] = []
        self.states: list[tuple[str, str | None]] = []
        self.saved = 0
        self.gone = False
        self.texts: dict[str, str] = {}

    async def due_github_sources(self, limit: int, every_s: int) -> list[Binding]:
        return [self.b]

    async def active_paths(self, source_id: str) -> dict[str, str]:
        return {p: a for p, (a, _) in self.active.items()}

    async def delete_artifact_paths(self, source_id: str, paths: Sequence[str]) -> int:
        self.deleted.append(list(paths))
        for p in paths:
            self.active.pop(p, None)
        return len(paths)

    async def save_artifact(self, **kw: Any) -> SavedArtifact | None:
        if self.gone:
            return None
        prev = self.active.get(kw["path"])
        if prev and prev[1] == kw["content_sha256"]:
            return SavedArtifact(prev[0], 1, created=False)
        self.saved += 1
        self.texts[kw["path"]] = "\n".join(c.text for c in kw["chunks"])
        self.active[kw["path"]] = (f"a{self.saved}", kw["content_sha256"])
        assert kw["commit_sha"] and kw["parser"] == "github-text@1"
        return SavedArtifact(f"a{self.saved}", 1, created=True)

    async def mark_synced(self, source_id: str, ref: str, etag: str | None) -> None:
        self.synced.append((ref, etag))
        self.b = Binding(**{**self.b.__dict__, "last_synced_ref": ref or None, "etag": etag})

    async def defer_source(self, source_id: str, seconds: float, error_code: str) -> None:
        self.deferred.append(error_code)

    async def set_source_state(self, source_id: str, state: str, error_code: str | None = None) -> None:
        self.states.append((state, error_code))

    async def remove_source(self, source_id: str, reason: str) -> bool:
        self.removed.append(reason)
        return True


def binding(globs: tuple[str, ...] = ()) -> Binding:
    return Binding("s1", "ch", "c", 7, 11, "main", globs, None, None)


def sync(store: Store, repo: Repo, cap: int = 0) -> GithubSync:
    budget = WorkloadBudget(fakeredis.aioredis.FakeRedis(), WorkloadLimit("lens.sync", cap, "hour"))
    return GithubSync(store=store, github=repo, budget=budget, every_s=600)  # type: ignore[arg-type]


async def test_first_walk_then_304_then_compare_with_deletes() -> None:
    repo, store = Repo(), Store(binding(("docs/**", "*.md")))
    repo.commit(
        "c1",
        {
            "README.md": b"# Lens\nhello",
            "docs/api.md": b"POST /v1/ask",
            "src/app.py": b"print(1)",  # outside the globs
            "docs/.env": b"SECRET=1",  # secret-looking: never read
            "docs/logo.png": b"\x89PNG",  # not text
        },
    )
    s = sync(store, repo)
    assert await s.run_once() == 1
    assert sorted(store.active) == ["README.md", "docs/api.md"]
    assert store.synced[-1] == ("c1", '"c1"')

    repo.calls.clear()
    await s.run_once()
    assert repo.calls == ["token", "head"]  # 304: nothing else spent

    repo.commit("c2", {"README.md": b"# Lens\nhello v2", "docs/new.md": b"new page"})
    await s.run_once()
    assert "compare" in repo.calls and "tree" not in repo.calls
    assert store.deleted == [["docs/api.md"]]
    assert sorted(store.active) == ["README.md", "docs/new.md"]
    assert store.synced[-1][0] == "c2"


async def test_force_push_or_big_diff_walks_the_tree_and_deletes_missing() -> None:
    repo, store = Repo(), Store(binding())
    repo.commit("c1", {"a.md": b"a", "b.md": b"b"})
    s = sync(store, repo)
    await s.run_once()
    repo.commit("c2", {"a.md": b"a"})
    repo.compare_too_big = True
    await s.run_once()
    assert store.deleted == [["b.md"]]
    assert list(store.active) == ["a.md"]


@pytest.mark.parametrize("which", ["token_gone", "gone"])
async def test_lost_access_revokes_the_binding(which: str) -> None:
    repo, store = Repo(), Store(binding())
    repo.commit("c1", {"a.md": b"a"})
    setattr(repo, which, True)
    await sync(store, repo).run_once()
    assert store.removed == ["REVOKED"]
    assert store.synced == []


async def test_github_down_defers_and_keeps_the_last_commit() -> None:
    repo, store = Repo(), Store(binding())
    repo.commit("c1", {"a.md": b"a"})
    repo.down = True
    await sync(store, repo).run_once()
    assert store.deferred == ["github_unavailable"]
    assert store.removed == [] and store.synced == []


async def test_sync_budget_is_a_hard_limit() -> None:
    repo, store = Repo(), Store(binding())
    repo.commit("c1", {f"f{i}.md": f"file {i}".encode() for i in range(5)})
    await sync(store, repo, cap=3).run_once()
    assert store.deferred == ["budget_exceeded"]
    assert store.synced == []  # not marked synced: the next pass redoes it


async def test_binding_removed_mid_sync_stops_quietly() -> None:
    repo, store = Repo(), Store(binding())
    repo.commit("c1", {"a.md": b"a"})
    store.gone = True
    await sync(store, repo).run_once()
    assert store.synced == [] and store.deferred == []


async def test_binary_and_too_large_files_are_skipped() -> None:
    repo, store = Repo(), Store(binding())
    repo.commit("c1", {"notes.txt": b"\x00\x01binary", "big.md": b"x" * (1024 * 1024 + 1), "ok.md": b"fine"})
    await sync(store, repo).run_once()
    assert list(store.active) == ["ok.md"]


def test_wanted_filters() -> None:
    assert wanted("README.md", ())
    assert wanted("src/main.go", ("src/**",))
    assert wanted("src/pkg/a.go", ("src/**/*.go",))
    assert wanted("a.go", ("**/*.go",))
    assert not wanted("cmd/a.go", ("src/**",))
    assert wanted("docs/x.md", ("{docs,api}/*.md",))
    assert not wanted("docs/sub/x.md", ("docs/*.md",))
    for secret in (".env", "config/.env.local", "deploy/key.pem", "id_rsa", "infra/prod.tfvars", "x/credentials.json"):
        assert not wanted(secret, ()), secret
    for skipped in ("node_modules/a.js", "web/node_modules/a.js", "pnpm-lock.yaml", "go.sum", "img.png"):
        assert not wanted(skipped, ()), skipped
    assert wanted("Dockerfile", ()) and wanted("Makefile", ())


class Guest:
    def __init__(self, visible: bool) -> None:
        self.visible = visible

    async def guest_visible(self, pairs: Any) -> set[str]:
        return {c for c, _ in pairs} if self.visible else set()


async def test_private_repo_in_a_channel_that_became_guest_visible_is_revoked() -> None:
    """Q2 holds for the life of the binding (review P1)."""
    repo = Repo()
    repo.commit("c1", {"a.md": b"a"})
    store = Store(Binding(**{**binding().__dict__, "private": True}))
    budget = WorkloadBudget(fakeredis.aioredis.FakeRedis(), WorkloadLimit("lens.sync", 0, "hour"))
    s = GithubSync(store=store, github=repo, budget=budget, every_s=600, visibility=Guest(True))  # type: ignore[arg-type]
    await s.run_once()
    assert store.removed == ["REVOKED"] and repo.calls == [] and store.active == {}
    # Still private: syncs as usual. A public repo in a guest channel is fine.
    for private, guest in ((True, False), (False, True)):
        store = Store(Binding(**{**binding().__dict__, "private": private}))
        s = GithubSync(store=store, github=repo, budget=budget, every_s=600, visibility=Guest(guest))  # type: ignore[arg-type]
        await s.run_once()
        assert store.removed == [] and sorted(store.active) == ["a.md"]


async def test_committed_credentials_skip_the_file_and_assignments_are_redacted() -> None:
    """Review P2: the content is scanned, not only the file name."""
    repo, store = Repo(), Store(binding())
    key = "AKIA" + "ABCDEFGHIJKLMNOP"
    repo.commit(
        "c1",
        {
            "config/prod.yaml": f"aws:\n  key: {key}\n".encode(),
            "docs/setup.md": b"# Setup\ndb password: hunter2hunter\nuse ${DB_PASSWORD} in CI\n",
        },
    )
    await sync(store, repo).run_once()
    assert sorted(store.active) == ["docs/setup.md"]
    assert "hunter2hunter" not in store.texts["docs/setup.md"]
    assert "[REDACTED]" in store.texts["docs/setup.md"] and "${DB_PASSWORD}" in store.texts["docs/setup.md"]
    # A file that gains a key later loses its indexed version.
    repo.commit("c2", {"config/prod.yaml": b"x", "docs/setup.md": f"token: {key}".encode()})
    await sync(store, repo).run_once()
    assert "docs/setup.md" not in store.active
