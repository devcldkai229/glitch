"""Access-token verification (tokens issued by Identity, GL-ADR-065), same rules as the Go services.

Accept only RS256 tokens from the configured issuer, unexpired, with
`token_use=access` and the configured `client_id`. The issuer and JWKS URL
come from config, never from the token. JWKS outage → AuthUnavailable (503);
any other failure → InvalidToken (401). Forward-auth headers that disagree
with the verified claims are rejected.
"""

from __future__ import annotations

import asyncio
import json
import time
from collections.abc import Mapping
from dataclasses import dataclass
from typing import Any

import httpx
import jwt
from jwt.algorithms import RSAAlgorithm

HEADER_SUBJECT = "x-glitch-subject"
HEADER_ISSUER = "x-glitch-issuer"
HEADER_TOKEN_USE = "x-glitch-token-use"  # noqa: S105 - header name


class AuthError(Exception):
    status = 401
    code = "unauthorized"


class MissingToken(AuthError):
    pass


class InvalidToken(AuthError):
    pass


class ForwardAuthMismatch(AuthError):
    pass


class AuthUnavailable(AuthError):
    status = 503
    code = "auth_unavailable"


@dataclass(frozen=True)
class Claims:
    subject: str
    issuer: str
    client_id: str
    token_use: str


class JWKSVerifier:
    def __init__(
        self,
        issuer: str,
        client_id: str,
        jwks_url: str,
        *,
        ttl_s: float = 3600.0,
        min_refresh_s: float = 60.0,
        http: httpx.AsyncClient | None = None,
    ) -> None:
        if not issuer or not client_id or not jwks_url:
            raise ValueError("issuer, client_id and jwks_url are required")
        self.issuer = issuer
        self.client_id = client_id
        self.jwks_url = jwks_url
        self.ttl_s = ttl_s
        self.min_refresh_s = min_refresh_s
        self._http = http or httpx.AsyncClient(timeout=10.0)
        self._keys: dict[str, Any] = {}
        self._fetched = 0.0
        self._last_refresh = 0.0
        self._lock = asyncio.Lock()

    async def aclose(self) -> None:
        await self._http.aclose()

    async def _refresh(self) -> None:
        try:
            resp = await self._http.get(self.jwks_url)
            resp.raise_for_status()
            doc = resp.json()
        except (httpx.HTTPError, ValueError) as e:
            raise AuthUnavailable("jwks unavailable") from e
        keys: dict[str, Any] = {}
        for k in doc.get("keys", []):
            if k.get("kty") == "RSA" and k.get("kid") and k.get("use", "sig") == "sig":
                keys[str(k["kid"])] = RSAAlgorithm.from_jwk(json.dumps(k))
        if not keys:
            raise AuthUnavailable("jwks has no RSA signing keys")
        now = time.monotonic()
        self._keys, self._fetched, self._last_refresh = keys, now, now

    async def _key(self, kid: str) -> Any:
        now = time.monotonic()
        if kid in self._keys and now - self._fetched < self.ttl_s:
            return self._keys[kid]
        async with self._lock:
            now = time.monotonic()
            if kid in self._keys and now - self._fetched < self.ttl_s:
                return self._keys[kid]
            if self._keys and now - self._last_refresh < self.min_refresh_s:
                if kid in self._keys:
                    return self._keys[kid]
                raise InvalidToken("unknown key id")
            await self._refresh()
        if kid not in self._keys:
            raise InvalidToken("unknown key id")
        return self._keys[kid]

    async def verify(self, authorization: str | None) -> Claims:
        raw = (authorization or "").strip()
        for prefix in ("Bearer ", "bearer "):
            if raw.startswith(prefix):
                raw = raw[len(prefix) :].strip()
        if not raw:
            raise MissingToken("missing bearer token")
        try:
            header = jwt.get_unverified_header(raw)
        except jwt.PyJWTError as e:
            raise InvalidToken("malformed token") from e
        if header.get("alg") != "RS256" or not header.get("kid"):
            raise InvalidToken("unsupported token header")
        key = await self._key(str(header["kid"]))
        try:
            claims = jwt.decode(
                raw,
                key=key,
                algorithms=["RS256"],
                issuer=self.issuer,
                options={"require": ["exp", "iss", "sub"], "verify_aud": False},
            )
        except jwt.PyJWTError as e:
            raise InvalidToken("invalid token") from e
        if claims.get("token_use") != "access":
            raise InvalidToken("not an access token")
        if claims.get("client_id") != self.client_id:
            raise InvalidToken("wrong client")
        return Claims(
            subject=str(claims["sub"]),
            issuer=str(claims["iss"]),
            client_id=str(claims["client_id"]),
            token_use="access",  # noqa: S106 - claim value, not a secret
        )


def check_forward_headers(claims: Claims, headers: Mapping[str, str]) -> None:
    """Gateway headers are optional, but when present they must match the token."""
    for name, value in (
        (HEADER_SUBJECT, claims.subject),
        (HEADER_ISSUER, claims.issuer),
        (HEADER_TOKEN_USE, claims.token_use),
    ):
        got = headers.get(name)
        if got and got != value:
            raise ForwardAuthMismatch("forward-auth claim mismatch")
