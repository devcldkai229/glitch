"""GitHub App adapter (plan §3.2-§3.3, §4.3).

- User authorization (OAuth code + PKCE): the user-to-server token is used
  once, to list the repos the user may share (Q1), then revoked. It is never
  stored or logged.
- Installation tokens (C2) are minted per sync, scoped to one repo with
  `contents:read` + `metadata:read`, and live in memory only.

Nothing here logs a token, a code, a file path or file content.
"""

from __future__ import annotations

import base64
import time
from dataclasses import dataclass
from pathlib import Path
from typing import Any
from urllib.parse import urlencode

import httpx
import jwt

from glitch_ai.clients.http import Unavailable

API_VERSION = "2022-11-28"
MAX_INSTALLATIONS = 20
MAX_REPO_PAGES = 5  # 100 repos per page


class GitHubRejected(Exception):
    """GitHub refused the request (bad code, revoked app, missing repo)."""

    def __init__(self, code: str, status: int = 0) -> None:
        super().__init__(code)
        self.code, self.status = code, status


@dataclass(frozen=True)
class Repo:
    repo_id: int
    full_name: str
    private: bool
    permission: str  # admin | maintain | push | triage | pull
    installation_id: int
    account_login: str
    default_branch: str

    def to_json(self) -> dict[str, Any]:
        return {
            "repo_id": self.repo_id,
            "full_name": self.full_name,
            "private": self.private,
            "permission": self.permission,
            "installation_id": self.installation_id,
            "default_branch": self.default_branch,
        }

    @classmethod
    def from_json(cls, d: dict[str, Any]) -> Repo:
        return cls(
            repo_id=int(d["repo_id"]),
            full_name=str(d["full_name"]),
            private=bool(d["private"]),
            permission=str(d["permission"]),
            installation_id=int(d["installation_id"]),
            account_login=str(d.get("account_login") or ""),
            default_branch=str(d.get("default_branch") or "main"),
        )


_RANK = ("admin", "maintain", "push", "triage", "pull")


def permission_of(perms: dict[str, Any] | None) -> str:
    """Highest permission GitHub reports for the user on a repo ("" = none)."""
    for p in _RANK:
        if perms and perms.get(p):
            return p
    return ""


def may_share(private: bool, permission: str) -> bool:
    """Q1: a private repo needs admin or maintain; a public repo needs read."""
    if private:
        return permission in ("admin", "maintain")
    return permission in _RANK


@dataclass(frozen=True)
class GitHubConfig:
    app_id: str
    client_id: str
    client_secret: str
    key_file: str
    app_slug: str
    redirect_uri: str
    api_url: str = "https://api.github.com"
    web_url: str = "https://github.com"

    @property
    def oauth_ready(self) -> bool:
        return bool(self.client_id and self.client_secret and self.redirect_uri)

    @property
    def app_ready(self) -> bool:
        return bool(self.app_id and self.key_file)


class GitHubClient:
    def __init__(self, cfg: GitHubConfig, *, transport: httpx.AsyncBaseTransport | None = None) -> None:
        self.cfg = cfg
        headers = {"Accept": "application/vnd.github+json", "X-GitHub-Api-Version": API_VERSION}
        self._api = httpx.AsyncClient(
            base_url=cfg.api_url.rstrip("/"),
            headers=headers,
            timeout=httpx.Timeout(15.0, connect=5.0),
            follow_redirects=False,
            transport=transport,
        )
        self._web = httpx.AsyncClient(
            base_url=cfg.web_url.rstrip("/"),
            headers={"Accept": "application/json"},
            timeout=httpx.Timeout(15.0, connect=5.0),
            follow_redirects=False,
            transport=transport,
        )
        self._key: str | None = None

    # -- user authorization (C1) ----------------------------------------------
    def authorize_url(self, state: str, code_challenge: str) -> str:
        q = urlencode(
            {
                "client_id": self.cfg.client_id,
                "redirect_uri": self.cfg.redirect_uri,
                "state": state,
                "code_challenge": code_challenge,
                "code_challenge_method": "S256",
                "allow_signup": "false",
            }
        )
        return f"{self.cfg.web_url.rstrip('/')}/login/oauth/authorize?{q}"

    def install_url(self) -> str | None:
        if not self.cfg.app_slug:
            return None
        return f"{self.cfg.web_url.rstrip('/')}/apps/{self.cfg.app_slug}/installations/new"

    async def exchange(self, code: str, verifier: str) -> str:
        """Authorization code + PKCE verifier → user-to-server token (kept by the caller only)."""
        try:
            r = await self._web.post(
                "/login/oauth/access_token",
                data={
                    "client_id": self.cfg.client_id,
                    "client_secret": self.cfg.client_secret,
                    "code": code,
                    "redirect_uri": self.cfg.redirect_uri,
                    "code_verifier": verifier,
                },
            )
        except httpx.HTTPError as e:
            raise Unavailable("github.oauth") from e
        if r.status_code >= 500:
            raise Unavailable(f"github.oauth: {r.status_code}")
        body = r.json() if r.headers.get("content-type", "").startswith("application/json") else {}
        token = body.get("access_token")
        if r.status_code != 200 or not token:
            raise GitHubRejected("invalid_grant", r.status_code)
        return str(token)

    async def shareable_repos(self, user_token: str) -> list[Repo]:
        """Repos the app is installed on that the user may share (Q1)."""
        auth = {"Authorization": f"Bearer {user_token}"}
        inst = await self._get_json("/user/installations", auth, {"per_page": 100})
        out: list[Repo] = []
        for i in (inst.get("installations") or [])[:MAX_INSTALLATIONS]:
            if i.get("suspended_at"):
                continue
            iid = int(i["id"])
            login = str((i.get("account") or {}).get("login") or "")
            for page in range(1, MAX_REPO_PAGES + 1):
                body = await self._get_json(
                    f"/user/installations/{iid}/repositories", auth, {"per_page": 100, "page": page}
                )
                repos = body.get("repositories") or []
                for r in repos:
                    perm = permission_of(r.get("permissions"))
                    private = bool(r.get("private"))
                    if not may_share(private, perm):
                        continue
                    out.append(
                        Repo(
                            repo_id=int(r["id"]),
                            full_name=str(r["full_name"]),
                            private=private,
                            permission=perm,
                            installation_id=iid,
                            account_login=login,
                            default_branch=str(r.get("default_branch") or "main"),
                        )
                    )
                if len(repos) < 100:
                    break
        return out

    async def revoke(self, user_token: str) -> None:
        """Best effort: the token was needed for one check only."""
        try:
            await self._api.request(
                "DELETE",
                f"/applications/{self.cfg.client_id}/token",
                auth=(self.cfg.client_id, self.cfg.client_secret),
                json={"access_token": user_token},
            )
        except httpx.HTTPError:
            return

    # -- installation access (C2) ----------------------------------------------
    def _app_jwt(self) -> str:
        if self._key is None:
            self._key = Path(self.cfg.key_file).read_text(encoding="utf8")
        now = int(time.time())
        return jwt.encode({"iat": now - 60, "exp": now + 540, "iss": self.cfg.app_id}, self._key, algorithm="RS256")

    async def installation_token(self, installation_id: int, repo_id: int) -> str:
        """1-hour token for one repo, read-only. 404/401/403 → GitHubRejected (revoke)."""
        try:
            r = await self._api.post(
                f"/app/installations/{installation_id}/access_tokens",
                headers={"Authorization": f"Bearer {self._app_jwt()}"},
                json={"repository_ids": [repo_id], "permissions": {"contents": "read", "metadata": "read"}},
            )
        except httpx.HTTPError as e:
            raise Unavailable("github.installation_token") from e
        if r.status_code in (401, 403, 404, 422):
            raise GitHubRejected("installation_gone", r.status_code)
        if r.status_code != 201:
            raise Unavailable(f"github.installation_token: {r.status_code}")
        return str(r.json()["token"])

    async def head_commit(
        self, token: str, repo_id: int, branch: str, etag: str | None
    ) -> tuple[str | None, str | None]:
        """(sha, etag) of the branch head; (None, etag) when unchanged (304)."""
        headers = {"Authorization": f"Bearer {token}"}
        if etag:
            headers["If-None-Match"] = etag
        r = await self._request("GET", f"/repositories/{repo_id}/commits/{branch}", headers)
        if r.status_code == 304:
            return None, etag
        body = r.json()
        return str(body["sha"]), r.headers.get("etag")

    async def tree(self, token: str, repo_id: int, sha: str) -> tuple[list[dict[str, Any]], bool]:
        """Every blob of a commit: [{path, sha, size}], truncated flag."""
        r = await self._request(
            "GET", f"/repositories/{repo_id}/git/trees/{sha}", {"Authorization": f"Bearer {token}"}, {"recursive": "1"}
        )
        body = r.json()
        blobs = [
            {"path": str(t["path"]), "sha": str(t["sha"]), "size": int(t.get("size") or 0)}
            for t in body.get("tree") or []
            if t.get("type") == "blob"
        ]
        return blobs, bool(body.get("truncated"))

    async def compare(self, token: str, repo_id: int, base: str, head: str) -> list[dict[str, Any]] | None:
        """Changed files [{path, sha, status, previous_path}]; None when the diff is too big to trust."""
        r = await self._request(
            "GET", f"/repositories/{repo_id}/compare/{base}...{head}", {"Authorization": f"Bearer {token}"}
        )
        body = r.json()
        files = body.get("files")
        if files is None or len(files) >= 300:  # GitHub caps the list at 300: walk the tree instead
            return None
        return [
            {
                "path": str(f["filename"]),
                "sha": str(f.get("sha") or ""),
                "status": str(f.get("status") or "modified"),
                "previous_path": f.get("previous_filename"),
            }
            for f in files
        ]

    async def blob(self, token: str, repo_id: int, sha: str, max_bytes: int) -> bytes:
        r = await self._request("GET", f"/repositories/{repo_id}/git/blobs/{sha}", {"Authorization": f"Bearer {token}"})
        body = r.json()
        if int(body.get("size") or 0) > max_bytes:
            raise GitHubRejected("too_large")
        if body.get("encoding") != "base64":
            raise GitHubRejected("unsupported_encoding")
        data = base64.b64decode(str(body.get("content") or ""))
        if len(data) > max_bytes:
            raise GitHubRejected("too_large")
        return data

    # -- plumbing ----------------------------------------------------------------
    async def _request(
        self, method: str, path: str, headers: dict[str, str], params: dict[str, Any] | None = None
    ) -> httpx.Response:
        try:
            r = await self._api.request(method, path, headers=headers, params=params)
        except httpx.HTTPError as e:
            raise Unavailable("github.api") from e
        if r.status_code in (200, 304):
            return r
        if r.status_code in (401, 404):
            raise GitHubRejected("not_found", r.status_code)  # app removed, repo gone or access lost
        if r.status_code == 403 and r.headers.get("x-ratelimit-remaining") == "0":
            raise Unavailable("github.rate_limited")
        if r.status_code in (403, 409, 422):
            raise GitHubRejected("refused", r.status_code)
        raise Unavailable(f"github.api: {r.status_code}")

    async def _get_json(self, path: str, headers: dict[str, str], params: dict[str, Any]) -> dict[str, Any]:
        r = await self._request("GET", path, headers, params)
        body: dict[str, Any] = r.json()
        return body

    async def aclose(self) -> None:
        await self._api.aclose()
        await self._web.aclose()
