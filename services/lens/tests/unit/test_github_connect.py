"""C1: GitHub connect. Wrong state, another user's flow, missing sharing
right (Q1), private repo in a guest-visible channel (Q2), consent, Lens off,
and the user token is never kept."""

from __future__ import annotations

import json
from typing import Any
from urllib.parse import parse_qs, urlparse

import fakeredis.aioredis
import httpx
import pytest

from lens.adapters.outbound.github import GitHubClient, GitHubConfig, GitHubRejected, Repo, may_share, permission_of
from lens.adapters.postgres.store import ChannelSettings, NotFoundError
from lens.application.github_connect import (
    AlreadyBound,
    ConsentRequired,
    GithubConnect,
    GithubPermission,
    GithubUnconfigured,
    InvalidState,
    LensOff,
    PrivateRepoPublicChannel,
    valid_branch,
    valid_glob,
)
from lens.application.service import Forbidden, InvalidInput, LensService
from tests.unit.fakes import FakeCommunity, FakeStore, FakeUsage, FakeVisibility, uid

PRIVATE_ADMIN = Repo(11, "acme/api", True, "admin", 7, "acme", "main")
PUBLIC_READ = Repo(12, "acme/docs", False, "pull", 7, "acme", "main")


class FakeGitHub:
    def __init__(self) -> None:
        self.repos = [PRIVATE_ADMIN, PUBLIC_READ]
        self.tokens: list[str] = []
        self.revoked: list[str] = []
        self.reject = False

    def authorize_url(self, state: str, code_challenge: str) -> str:
        return f"https://github.test/login/oauth/authorize?state={state}&code_challenge={code_challenge}"

    def install_url(self) -> str | None:
        return "https://github.test/apps/glitch-lens/installations/new"

    async def exchange(self, code: str, verifier: str) -> str:
        if self.reject:
            raise GitHubRejected("invalid_grant")
        t = f"ghu_{code}"
        self.tokens.append(t)
        return t

    async def shareable_repos(self, user_token: str) -> list[Repo]:
        return list(self.repos)

    async def revoke(self, user_token: str) -> None:
        self.revoked.append(user_token)


class World:
    def __init__(self, *, guest_visible: bool = False, lens_on: bool = True) -> None:
        self.manager, self.reader, self.cid, self.ch = uid(), uid(), uid(), uid()
        self.store = FakeStore()
        if lens_on:
            self.store.settings[self.ch] = ChannelSettings(self.ch, self.cid, True, False, "v", 1)
        self.community = FakeCommunity(
            community_of={self.ch: self.cid},
            readers={(self.manager, self.ch), (self.reader, self.ch)},
            managers={(self.manager, self.ch)},
        )
        self.visibility = FakeVisibility({self.ch} if guest_visible else set())
        self.service = LensService(
            store=self.store,  # type: ignore[arg-type]
            community=self.community,
            visibility=self.visibility,
            ask_budget=FakeUsage(),
            ask_cap=0,
        )
        self.gh = FakeGitHub()
        self.kv = fakeredis.aioredis.FakeRedis(decode_responses=True)
        self.connect = GithubConnect(service=self.service, github=self.gh, kv=self.kv, enabled=True)  # type: ignore[arg-type]

    async def authorized(self) -> str:
        url = await self.connect.start(self.manager, self.ch)
        state = parse_qs(urlparse(url).query)["state"][0]
        out = await self.connect.callback(self.manager, "code1", state)
        return str(out["pick_token"])


async def test_full_flow_binds_and_never_keeps_the_user_token() -> None:
    w = World()
    pick = await w.authorized()
    assert w.gh.revoked == w.gh.tokens == ["ghu_code1"]
    for key in await w.kv.keys("*"):
        assert "ghu_" not in (await w.kv.get(key) or "")
    listed = await w.connect.repos(w.manager, pick)
    assert [r["full_name"] for r in listed["items"]] == ["acme/api", "acme/docs"]
    assert all(r["allowed_here"] for r in listed["items"])
    src = await w.connect.bind(
        w.manager, w.ch, pick_token=pick, repo_id=11, branch="main", path_globs=["docs/**", "*.md"], consent=True
    )
    assert (src.kind, src.state, src.sensitivity, src.granted_by) == ("GITHUB", "PENDING", "PRIVATE", w.manager)
    assert w.store.github[src.id]["path_globs"] == ["docs/**", "*.md"]
    public = await w.connect.bind(
        w.manager, w.ch, pick_token=pick, repo_id=12, branch="main", path_globs=[], consent=True
    )
    assert public.sensitivity == "PUBLIC"
    with pytest.raises(AlreadyBound):
        await w.connect.bind(w.manager, w.ch, pick_token=pick, repo_id=12, branch="main", path_globs=[], consent=True)


async def test_pkce_challenge_matches_the_stored_verifier() -> None:
    import base64
    import hashlib

    w = World()
    url = await w.connect.start(w.manager, w.ch)
    q = parse_qs(urlparse(url).query)
    [key] = await w.kv.keys("lens:gh:state:*")
    st = json.loads(await w.kv.get(key))
    expected = base64.urlsafe_b64encode(hashlib.sha256(st["verifier"].encode()).digest()).rstrip(b"=").decode()
    assert q["code_challenge"][0] == expected
    assert q["state"][0] not in key  # Redis holds a hash of the state, not the state


async def test_wrong_or_reused_state_is_refused() -> None:
    w = World()
    with pytest.raises(InvalidState):
        await w.connect.callback(w.manager, "c", "forged-state")
    url = await w.connect.start(w.manager, w.ch)
    state = parse_qs(urlparse(url).query)["state"][0]
    await w.connect.callback(w.manager, "c", state)
    with pytest.raises(InvalidState):
        await w.connect.callback(w.manager, "c", state)  # one use only


async def test_another_users_state_is_refused_and_burned() -> None:
    w = World()
    url = await w.connect.start(w.manager, w.ch)
    state = parse_qs(urlparse(url).query)["state"][0]
    with pytest.raises(InvalidState):
        await w.connect.callback(w.reader, "c", state)
    with pytest.raises(InvalidState):
        await w.connect.callback(w.manager, "c", state)
    assert w.gh.tokens == []  # no code exchange happened


async def test_bad_code_is_invalid_state() -> None:
    w = World()
    w.gh.reject = True
    url = await w.connect.start(w.manager, w.ch)
    with pytest.raises(InvalidState):
        await w.connect.callback(w.manager, "c", parse_qs(urlparse(url).query)["state"][0])


async def test_only_managers_of_a_lens_channel_can_start() -> None:
    w = World()
    with pytest.raises(Forbidden):
        await w.connect.start(w.reader, w.ch)
    with pytest.raises(NotFoundError):
        await w.connect.start(uid(), w.ch)  # cannot read the channel: hidden
    off = World(lens_on=False)
    with pytest.raises(LensOff):
        await off.connect.start(off.manager, off.ch)


async def test_unconfigured_github_answers_503_code() -> None:
    w = World()
    w.connect.enabled = False
    with pytest.raises(GithubUnconfigured):
        await w.connect.start(w.manager, w.ch)


async def test_repo_outside_the_pick_list_is_github_permission() -> None:
    w = World()
    pick = await w.authorized()
    with pytest.raises(GithubPermission):
        await w.connect.bind(w.manager, w.ch, pick_token=pick, repo_id=999, branch="main", path_globs=[], consent=True)


async def test_private_repo_cannot_go_to_a_guest_visible_channel() -> None:
    w = World(guest_visible=True)
    pick = await w.authorized()
    listed = await w.connect.repos(w.manager, pick)
    assert {r["full_name"]: r["allowed_here"] for r in listed["items"]} == {"acme/api": False, "acme/docs": True}
    with pytest.raises(PrivateRepoPublicChannel):
        await w.connect.bind(w.manager, w.ch, pick_token=pick, repo_id=11, branch="main", path_globs=[], consent=True)
    ok = await w.connect.bind(w.manager, w.ch, pick_token=pick, repo_id=12, branch="main", path_globs=[], consent=True)
    assert ok.sensitivity == "PUBLIC"


async def test_consent_and_input_are_checked_before_anything_else() -> None:
    w = World()
    pick = await w.authorized()
    with pytest.raises(ConsentRequired):
        await w.connect.bind(w.manager, w.ch, pick_token=pick, repo_id=11, branch="main", path_globs=[], consent=False)
    for bad_branch in ("../x", "-x", "a b", "x.lock", ""):
        with pytest.raises(InvalidInput):
            await w.connect.bind(
                w.manager, w.ch, pick_token=pick, repo_id=11, branch=bad_branch, path_globs=[], consent=True
            )
    with pytest.raises(InvalidInput):
        await w.connect.bind(
            w.manager, w.ch, pick_token=pick, repo_id=11, branch="main", path_globs=["../etc/*"], consent=True
        )


async def test_pick_token_is_bound_to_user_and_channel() -> None:
    w = World()
    pick = await w.authorized()
    with pytest.raises(NotFoundError):
        await w.connect.repos(w.reader, pick)
    other = uid()
    w.community.community_of[other] = w.cid
    w.community.readers.add((w.manager, other))
    w.community.managers.add((w.manager, other))
    w.store.settings[other] = ChannelSettings(other, w.cid, True, False, "v", 1)
    with pytest.raises(NotFoundError):
        await w.connect.bind(w.manager, other, pick_token=pick, repo_id=11, branch="main", path_globs=[], consent=True)


async def test_manager_who_lost_the_role_cannot_bind() -> None:
    w = World()
    pick = await w.authorized()
    w.community.managers.clear()
    with pytest.raises(Forbidden):
        await w.connect.bind(w.manager, w.ch, pick_token=pick, repo_id=11, branch="main", path_globs=[], consent=True)


def test_q1_rule() -> None:
    assert may_share(True, "admin") and may_share(True, "maintain")
    assert not may_share(True, "push") and not may_share(True, "pull")
    assert may_share(False, "pull") and not may_share(False, "")
    assert permission_of({"admin": False, "maintain": True, "pull": True}) == "maintain"
    assert permission_of(None) == ""


def test_branch_and_glob_rules() -> None:
    assert valid_branch("feature/lens-v1") and valid_branch("release-1.2")
    assert not valid_branch("a..b") and not valid_branch("/x") and not valid_branch("x//y")
    assert valid_glob("src/**/*.py") and valid_glob("{docs,api}/*.md")
    assert not valid_glob("/abs") and not valid_glob("a/../b") and not valid_glob("a b")


# -- the HTTP client against a mock GitHub ------------------------------------


def _client(handler: Any) -> GitHubClient:
    cfg = GitHubConfig(
        app_id="1",
        client_id="Iv1.test",
        client_secret="s" * 40,
        key_file="",
        app_slug="glitch-lens",
        redirect_uri="http://localhost:3000/api/bff/lens-github/callback",
    )
    return GitHubClient(cfg, transport=httpx.MockTransport(handler))


async def test_client_lists_only_shareable_repos_and_skips_suspended_installs() -> None:
    def handler(req: httpx.Request) -> httpx.Response:
        assert req.headers["authorization"] == "Bearer ghu_x"
        if req.url.path == "/user/installations":
            return httpx.Response(
                200,
                json={
                    "installations": [
                        {"id": 7, "account": {"login": "acme"}},
                        {"id": 8, "account": {"login": "old"}, "suspended_at": "2026-01-01T00:00:00Z"},
                    ]
                },
            )
        assert req.url.path == "/user/installations/7/repositories"
        return httpx.Response(
            200,
            json={
                "repositories": [
                    {"id": 1, "full_name": "acme/a", "private": True, "permissions": {"admin": True, "pull": True}},
                    {"id": 2, "full_name": "acme/b", "private": True, "permissions": {"push": True, "pull": True}},
                    {"id": 3, "full_name": "acme/c", "private": False, "permissions": {"pull": True}},
                ]
            },
        )

    gh = _client(handler)
    repos = await gh.shareable_repos("ghu_x")
    assert [(r.full_name, r.permission, r.installation_id) for r in repos] == [
        ("acme/a", "admin", 7),
        ("acme/c", "pull", 7),
    ]
    await gh.aclose()


async def test_client_exchange_sends_the_verifier_and_maps_errors() -> None:
    seen: dict[str, Any] = {}

    def handler(req: httpx.Request) -> httpx.Response:
        seen.update(parse_qs(req.content.decode()))
        if seen["code"] == ["bad"]:
            return httpx.Response(200, json={"error": "bad_verification_code"})
        return httpx.Response(200, json={"access_token": "ghu_ok", "token_type": "bearer"})

    gh = _client(handler)
    assert await gh.exchange("good", "ver") == "ghu_ok"
    assert seen["code_verifier"] == ["ver"]
    with pytest.raises(GitHubRejected):
        await gh.exchange("bad", "ver")
    url = urlparse(gh.authorize_url("st", "ch"))
    assert parse_qs(url.query)["code_challenge_method"] == ["S256"]
    await gh.aclose()
