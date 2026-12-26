"""Ops token verification and platform RBAC for Python services (GL-ADR-068).

Same rules as libs/go/platform/opsauth (contracts/ops/ops-auth.md):

- RS256 ops tokens from the configured ops issuer, aud and client_id
  ``glitch-ops``, ``token_use=ops_access``; issuer and JWKS URL come from
  config, never from the token. The ops JWKS is an Identity internal route,
  fetched with the service's Identity internal key.
- The route's permission must be granted by the token roles at a policy
  version this service knows (generated catalogue, glitch_ai.gen.ops_catalog).
- Writes (T1+) introspect the session at Identity; answers are cached at most
  10 s, errors never. Identity unreachable -> 503 (fail closed).
- T2+ need MFA within 5 minutes and ``Idempotency-Key``; T1+ a reason code;
  T3 actions an approval id.

No Python service mounts /ops routes yet; this module is ready for them.
"""

from __future__ import annotations

import asyncio
import json
import re
import time
from collections.abc import Awaitable, Callable, Mapping
from dataclasses import dataclass, field
from typing import Any
from urllib.parse import unquote
from uuid import UUID

import httpx
import jwt
from jwt.algorithms import RSAAlgorithm

from glitch_ai.gen.ops_catalog import PERMISSIONS, POLICY_VERSION, REASON_CODES, ROLES

AUDIENCE = "glitch-ops"
TOKEN_USE = "ops_access"  # noqa: S105 - claim value
STEP_UP_WINDOW_S = 300
MAX_NOTE = 500
_TIERS = {"T0": 0, "T1": 1, "T2": 2, "T3": 3}
_IDEMPOTENCY = re.compile(r"^[\x21-\x7e]{8,128}$")


class OpsError(Exception):
    """An /ops refusal: HTTP status and error code for {"error": code}."""

    def __init__(self, status: int, code: str, message: str = "", extra: dict[str, Any] | None = None) -> None:
        super().__init__(message or code)
        self.status = status
        self.code = code
        self.extra = extra or {}


def _unauthorized() -> OpsError:
    return OpsError(401, "unauthorized", "a valid ops token is required")


def _unavailable() -> OpsError:
    return OpsError(503, "authority_unavailable", "ops authority unavailable")


@dataclass(frozen=True)
class OpsClaims:
    staff_id: UUID
    session_id: UUID
    roles: tuple[str, ...]
    perm_ver: int
    auth_time: int
    mfa_at: int
    amr: tuple[str, ...]


@dataclass(frozen=True)
class Decision:
    active: bool
    allowed: bool
    staff_id: UUID
    policy_version: int
    mfa_at: int
    denied_reason: str | None = None
    roles: tuple[str, ...] = ()
    linked_user_id: UUID | None = None


@dataclass(frozen=True)
class OpsPrincipal:
    claims: OpsClaims
    permission: str
    tier: int
    policy_version: int
    decision: Decision | None = None
    reason_code: str | None = None
    reason_note: str | None = None
    case_id: UUID | None = None
    approval_id: UUID | None = None
    idempotency_key: str | None = None


def granted(roles: tuple[str, ...] | list[str], permission: str) -> bool:
    return any(permission in ROLES.get(r, ()) for r in roles)


class OpsVerifier:
    def __init__(
        self,
        issuer: str,
        jwks_url: str,
        internal_key: str,
        *,
        http: httpx.AsyncClient | None = None,
        ttl_s: float = 3600.0,
        min_refresh_s: float = 60.0,
        leeway_s: int = 30,
    ) -> None:
        if not issuer.startswith("https://") or not jwks_url or not internal_key:
            raise ValueError("ops issuer (https), jwks_url and internal_key are required")
        self.issuer = issuer
        self.jwks_url = jwks_url
        self._key = internal_key
        self._http = http or httpx.AsyncClient(timeout=5.0)
        self.ttl_s = ttl_s
        self.min_refresh_s = min_refresh_s
        self.leeway_s = leeway_s
        self._keys: dict[str, Any] = {}
        self._fetched = 0.0
        self._tried = 0.0
        self._lock = asyncio.Lock()

    async def _refresh(self) -> None:
        try:
            resp = await self._http.get(self.jwks_url, headers={"X-Glitch-Internal-Key": self._key})
            resp.raise_for_status()
            doc = resp.json()
        except (httpx.HTTPError, ValueError) as e:
            raise _unavailable() from e
        keys = {}
        for k in doc.get("keys", []):
            if k.get("kty") != "RSA" or not k.get("kid"):
                continue
            pub = RSAAlgorithm.from_jwk(json.dumps(k))
            if getattr(pub, "key_size", 0) < MIN_RSA_BITS:
                continue  # as the Go verifier: no key below 2048 bits
            keys[str(k["kid"])] = pub
        if not keys:
            raise _unavailable()
        self._keys, self._fetched = keys, time.monotonic()

    async def _public_key(self, kid: str) -> Any:
        async with self._lock:
            now = time.monotonic()
            if kid in self._keys and now - self._fetched < self.ttl_s:
                return self._keys[kid]
            if now - self._tried < self.min_refresh_s:
                if kid in self._keys:
                    return self._keys[kid]
                raise _unavailable() if not self._keys else _unauthorized()
            self._tried = now
            try:
                await self._refresh()
            except OpsError:
                if kid in self._keys:
                    return self._keys[kid]
                raise
            if kid not in self._keys:
                raise _unauthorized()
            return self._keys[kid]

    async def verify(self, authorization: str | None) -> OpsClaims:
        raw = (authorization or "").strip()
        if raw[:7].lower() == "bearer ":
            raw = raw[7:].strip()
        if not raw:
            raise _unauthorized()
        try:
            header = jwt.get_unverified_header(raw)
        except jwt.PyJWTError as e:
            raise _unauthorized() from e
        if header.get("alg") != "RS256" or not header.get("kid"):
            raise _unauthorized()
        key = await self._public_key(str(header["kid"]))
        try:
            c = jwt.decode(
                raw,
                key=key,
                algorithms=["RS256"],
                issuer=self.issuer,
                audience=AUDIENCE,
                leeway=self.leeway_s,
                options={"require": ["exp", "iss", "sub", "aud", "iat"]},
            )
        except jwt.PyJWTError as e:
            raise _unauthorized() from e
        return _claims(c)


def _claims(c: Mapping[str, Any]) -> OpsClaims:
    if c.get("token_use") != TOKEN_USE or c.get("client_id") != AUDIENCE:
        raise _unauthorized()
    try:
        staff, sid = UUID(str(c["sub"])), UUID(str(c["sid"]))
        roles = tuple(str(r) for r in c["roles"])
        amr = tuple(str(a) for a in c["amr"])
        perm_ver, auth_time, mfa_at = c["perm_ver"], c["auth_time"], c["mfa_at"]
    except (KeyError, TypeError, ValueError) as e:
        raise _unauthorized() from e
    if not all(isinstance(v, int) and not isinstance(v, bool) for v in (perm_ver, auth_time, mfa_at)) or perm_ver < 1:
        raise _unauthorized()
    if not all(r in ROLES for r in roles) or staff.int == 0 or sid.int == 0:
        raise _unauthorized()
    return OpsClaims(staff, sid, roles, perm_ver, auth_time, mfa_at, amr)


@dataclass
class OpsIntrospector:
    url: str
    internal_key: str
    http: httpx.AsyncClient = field(default_factory=lambda: httpx.AsyncClient(timeout=2.0))
    ttl_s: float = 10.0
    _cache: dict[tuple[UUID, UUID, str], tuple[float, Decision]] = field(default_factory=dict)

    async def introspect(self, sid: UUID, sub: UUID, permission: str) -> Decision:
        key = (sid, sub, permission)
        ttl = min(self.ttl_s, 10.0)
        hit = self._cache.get(key)
        if hit and time.monotonic() - hit[0] < ttl:
            return hit[1]
        try:
            resp = await self.http.post(
                self.url,
                json={"sid": str(sid), "sub": str(sub), "permission": permission},
                headers={"X-Glitch-Internal-Key": self.internal_key},
            )
            resp.raise_for_status()
            d = resp.json()
            decision = Decision(
                active=bool(d["active"]),
                allowed=bool(d["allowed"]),
                staff_id=UUID(str(d["staff_id"])),
                policy_version=int(d["policy_version"]),
                mfa_at=int(d["mfa_at"]),
                denied_reason=d.get("denied_reason") or None,
                roles=tuple(d.get("roles") or ()),
                linked_user_id=UUID(d["linked_user_id"]) if d.get("linked_user_id") else None,
            )
        except (httpx.HTTPError, ValueError, KeyError, TypeError) as e:
            raise _unavailable() from e
        if len(self._cache) > 10_000:
            self._cache.clear()
        self._cache[key] = (time.monotonic(), decision)
        return decision


MIN_RSA_BITS = 2048


@dataclass(frozen=True)
class OpsDenial:
    """A refused request after the token verified; record it as a DENIED audit row."""

    permission: str
    staff_id: UUID
    session_id: UUID
    reason: str
    reason_code: str | None
    case_id: UUID | None
    approval_id: UUID | None


OnDeny = Callable[[OpsDenial], Awaitable[None]]


def _safe_uuid(headers: Mapping[str, str], name: str) -> UUID | None:
    try:
        return _uuid_header(headers, name)
    except OpsError:
        return None


def _uuid_header(headers: Mapping[str, str], name: str) -> UUID | None:
    v = headers.get(name)
    if not v:
        return None
    try:
        u = UUID(v)
    except ValueError as e:
        raise OpsError(400, "invalid_header", "malformed ops header") from e
    if u.int == 0:
        raise OpsError(400, "invalid_header", "malformed ops header")
    return u


async def authorize(
    permission: str,
    headers: Mapping[str, str],
    verifier: OpsVerifier,
    introspector: OpsIntrospector | None,
    *,
    now: float | None = None,
    on_deny: OnDeny | None = None,
) -> OpsPrincipal:
    """Run the checks of contracts/ops/ops-auth.md; raise OpsError on refusal.

    ``headers`` must be case-insensitive (Starlette's ``request.headers`` is).
    ``on_deny`` records every refusal after the token verified, except an
    unavailable authority (as the Go guard's OnDeny).
    """
    perm = PERMISSIONS.get(permission)
    if perm is None or perm["grant_only"]:
        raise ValueError(f"unknown or grant-only permission {permission}")
    claims = await verifier.verify(headers.get("authorization"))
    try:
        return await _authorize(permission, perm, claims, headers, introspector, now)
    except OpsError as e:
        if on_deny is not None and e.code != "authority_unavailable":
            await on_deny(
                OpsDenial(
                    permission=permission,
                    staff_id=claims.staff_id,
                    session_id=claims.session_id,
                    reason=e.code,
                    reason_code=headers.get("x-glitch-ops-reason"),
                    case_id=_safe_uuid(headers, "x-glitch-case-id"),
                    approval_id=_safe_uuid(headers, "x-glitch-approval-id"),
                )
            )
        raise


async def _authorize(
    permission: str,
    perm: Any,
    claims: OpsClaims,
    headers: Mapping[str, str],
    introspector: OpsIntrospector | None,
    now: float | None,
) -> OpsPrincipal:
    tier = _TIERS[perm["tier"]]
    # Headers first, as the Go guard, so every refusal carries them.
    note = headers.get("x-glitch-ops-note")
    if note is not None:
        note = unquote(note)
        if len(note) > MAX_NOTE:
            raise OpsError(400, "invalid_header", "malformed ops header")
    idem = headers.get("idempotency-key")
    if idem is not None and not _IDEMPOTENCY.match(idem):
        raise OpsError(400, "invalid_header", "malformed ops header")
    case_id = _uuid_header(headers, "x-glitch-case-id")
    approval_id = _uuid_header(headers, "x-glitch-approval-id")
    reason = headers.get("x-glitch-ops-reason")
    if claims.perm_ver > POLICY_VERSION:
        raise OpsError(503, "policy_outdated", "this service has an older permission catalogue")
    if not granted(claims.roles, permission):
        raise OpsError(403, "permission_denied", f"missing permission {permission}")
    mfa_at, decision, policy = claims.mfa_at, None, POLICY_VERSION
    if tier >= 1:
        if introspector is None:
            raise _unavailable()
        decision = await introspector.introspect(claims.session_id, claims.staff_id, permission)
        if decision.policy_version > POLICY_VERSION:
            raise OpsError(503, "policy_outdated", "this service has an older permission catalogue")
        if not decision.active or not decision.allowed or decision.staff_id != claims.staff_id:
            r = decision.denied_reason or "permission_denied"
            status = 401 if r in ("session_inactive", "staff_inactive", "sub_mismatch") else 403
            raise OpsError(status, r, "the ops session may not do this")
        mfa_at, policy = decision.mfa_at, decision.policy_version
    t = time.time() if now is None else now
    if tier >= 2 and t - mfa_at > STEP_UP_WINDOW_S:
        raise OpsError(403, "step_up_required", "confirm with MFA again")
    if tier >= 1 and reason not in REASON_CODES:
        raise OpsError(400, "reason_required", "X-Glitch-Ops-Reason must be a reason code")
    if tier >= 2 and not idem:
        raise OpsError(400, "idempotency_key_required", "Idempotency-Key is required")
    if tier == 3 and not perm["approve"] and approval_id is None:
        raise OpsError(
            403,
            "approval_required",
            "this action needs an approval",
            {"approval_template": {"action": permission, "approved_by": perm["approved_by"]}},
        )
    if tier == 3 and not perm["approve"]:
        # No approvals client in Python yet: an id that is not claimed for
        # this exact operation must never pass, so refuse (fail closed).
        raise _unavailable()
    return OpsPrincipal(
        claims=claims,
        permission=permission,
        tier=tier,
        policy_version=policy,
        decision=decision,
        reason_code=reason,
        reason_note=note,
        case_id=case_id,
        approval_id=approval_id,
        idempotency_key=idem,
    )
