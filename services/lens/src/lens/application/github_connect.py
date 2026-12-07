"""Connect a GitHub repo to one channel (C1, plan §3.2, contracts/lens-api.md #4-#7).

1. start: a manager of a Lens-enabled channel gets a GitHub authorize URL
   (state + PKCE verifier kept 10 minutes in Redis, bound to user and channel).
2. callback: the same user brings back code + state; Lens exchanges the code,
   lists the repos the user may share (Q1), revokes the user token and keeps
   only that list behind a one-time pick token.
3. repos: the picker reads the list.
4. bind: the manager picks a repo, branch and globs and confirms consent; Lens
   re-checks the channel (Q2) and stores the binding. The sync worker (C2)
   reads the repo with an installation token.

No GitHub token is stored or logged; Redis keys are hashes of the secrets.
"""

from __future__ import annotations

import base64
import hashlib
import json
import re
import secrets
from collections.abc import Sequence
from typing import Any, Protocol

from lens.adapters.outbound.github import GitHubRejected, Repo, may_share
from lens.adapters.postgres.store import NotFoundError, Source
from lens.application.service import AiDisabled, InvalidInput, LensService

STATE_TTL_S = 600
PICK_TTL_S = 600
MAX_GITHUB_BINDINGS = 10
MAX_GLOBS = 10

_BRANCH = re.compile(r"^[A-Za-z0-9._/-]{1,200}$")
_GLOB = re.compile(r"^[A-Za-z0-9._/*?{},\[\]!-]{1,200}$")


class GithubUnconfigured(Exception):
    pass


class InvalidState(Exception):
    pass


class GithubPermission(Exception):
    pass


class PrivateRepoPublicChannel(Exception):
    pass


class AppNotInstalled(Exception):
    pass


class ConsentRequired(Exception):
    pass


class LensOff(Exception):
    pass


class AlreadyBound(Exception):
    pass


class BindingLimit(Exception):
    pass


class GitHubOAuth(Protocol):
    def authorize_url(self, state: str, code_challenge: str) -> str: ...

    def install_url(self) -> str | None: ...

    async def exchange(self, code: str, verifier: str) -> str: ...

    async def shareable_repos(self, user_token: str) -> list[Repo]: ...

    async def revoke(self, user_token: str) -> None: ...


def _h(secret: str) -> str:
    return hashlib.sha256(secret.encode()).hexdigest()


def valid_branch(branch: str) -> bool:
    return (
        bool(_BRANCH.match(branch))
        and ".." not in branch
        and not branch.startswith(("/", "-", "."))
        and not branch.endswith(("/", ".", ".lock"))
        and "//" not in branch
    )


def valid_glob(glob: str) -> bool:
    return bool(_GLOB.match(glob)) and ".." not in glob and not glob.startswith("/")


class GithubConnect:
    def __init__(self, *, service: LensService, github: GitHubOAuth, kv: Any, enabled: bool) -> None:
        self.service, self.github, self.kv, self.enabled = service, github, kv, enabled

    async def _lens_ready(self, user_id: str, channel_id: str) -> str:
        """Manager of a channel with Lens and AI on; returns the community id."""
        community_id = await self.service.manageable(user_id, channel_id)
        s = await self.service.store.get_settings(channel_id)
        if s is None or not s.lens_enabled:
            raise LensOff()
        if not await self.service.ai_on(community_id, channel_id):
            raise AiDisabled()
        return community_id

    # -- #4 --------------------------------------------------------------------
    async def start(self, user_id: str, channel_id: str) -> str:
        if not self.enabled:
            raise GithubUnconfigured()
        await self._lens_ready(user_id, channel_id)
        state = secrets.token_urlsafe(32)
        verifier = secrets.token_urlsafe(48)
        challenge = base64.urlsafe_b64encode(hashlib.sha256(verifier.encode()).digest()).rstrip(b"=").decode()
        await self.kv.set(
            f"lens:gh:state:{_h(state)}",
            json.dumps({"user_id": user_id, "channel_id": channel_id, "verifier": verifier}),
            ex=STATE_TTL_S,
        )
        return self.github.authorize_url(state, challenge)

    # -- #5 --------------------------------------------------------------------
    async def callback(self, user_id: str, code: str, state: str) -> dict[str, Any]:
        if not self.enabled:
            raise GithubUnconfigured()
        if not code or not state or len(code) > 200 or len(state) > 200:
            raise InvalidState()
        raw = await self.kv.getdel(f"lens:gh:state:{_h(state)}")  # one use, even when it fails below
        if raw is None:
            raise InvalidState()
        st = json.loads(raw)
        if st["user_id"] != user_id:
            raise InvalidState()  # another user's flow (login CSRF): never bind it to this one
        channel_id = str(st["channel_id"])
        await self._lens_ready(user_id, channel_id)
        try:
            token = await self.github.exchange(code, st["verifier"])
        except GitHubRejected as e:
            raise InvalidState() from e
        try:
            repos = await self.github.shareable_repos(token)
        finally:
            await self.github.revoke(token)
        pick = secrets.token_urlsafe(32)
        await self.kv.set(
            f"lens:gh:pick:{_h(pick)}",
            json.dumps(
                {
                    "user_id": user_id,
                    "channel_id": channel_id,
                    "repos": [{**r.to_json(), "account_login": r.account_login} for r in repos],
                }
            ),
            ex=PICK_TTL_S,
        )
        return {"pick_token": pick, "channel_id": channel_id, "expires_in": PICK_TTL_S}

    async def _pick(self, user_id: str, token: str) -> dict[str, Any]:
        if not token or len(token) > 200:
            raise NotFoundError()
        raw = await self.kv.get(f"lens:gh:pick:{_h(token)}")
        if raw is None:
            raise NotFoundError()
        p: dict[str, Any] = json.loads(raw)
        if p["user_id"] != user_id:
            raise NotFoundError()
        return p

    # -- #6 --------------------------------------------------------------------
    async def repos(self, user_id: str, token: str) -> dict[str, Any]:
        p = await self._pick(user_id, token)
        community_id = await self.service.manageable(user_id, p["channel_id"])
        guest = await self.service.visibility.guest_visible([(p["channel_id"], community_id)])
        public_channel = p["channel_id"] in guest
        items = [
            {
                **{k: v for k, v in r.items() if k != "account_login"},
                "allowed_here": not (r["private"] and public_channel),
            }
            for r in p["repos"]
        ]
        return {"channel_id": p["channel_id"], "items": items, "install_url": self.github.install_url()}

    # -- #7 --------------------------------------------------------------------
    async def bind(
        self,
        user_id: str,
        channel_id: str,
        *,
        pick_token: str,
        repo_id: int,
        branch: str,
        path_globs: Sequence[str],
        consent: bool,
    ) -> Source:
        if not consent:
            raise ConsentRequired()
        globs = list(dict.fromkeys(g.strip() for g in path_globs if g.strip()))
        if not valid_branch(branch) or len(globs) > MAX_GLOBS or not all(valid_glob(g) for g in globs):
            raise InvalidInput()
        community_id = await self._lens_ready(user_id, channel_id)
        p = await self._pick(user_id, pick_token)
        if p["channel_id"] != channel_id:
            raise NotFoundError()  # a pick is valid for the channel it started from only
        match = next((Repo.from_json(r) for r in p["repos"] if int(r["repo_id"]) == repo_id), None)
        if match is None or not may_share(match.private, match.permission):
            raise GithubPermission()
        if not match.installation_id:
            raise AppNotInstalled()
        if match.private:
            guest = await self.service.visibility.guest_visible([(channel_id, community_id)])
            if channel_id in guest:
                raise PrivateRepoPublicChannel()  # Q2
        counts = await self.service.store.source_counts(channel_id)
        if counts.get("GITHUB", 0) >= MAX_GITHUB_BINDINGS:
            raise BindingLimit()
        src = await self.service.store.add_github_source(
            channel_id=channel_id,
            community_id=community_id,
            installation_id=match.installation_id,
            account_login=match.account_login,
            repo_id=match.repo_id,
            repo_full_name=match.full_name,
            repo_private=match.private,
            branch=branch,
            path_globs=globs,
            sensitivity="PRIVATE" if match.private else "PUBLIC",
            granted_by=user_id,
        )
        if src is None:
            raise AlreadyBound()
        return src
