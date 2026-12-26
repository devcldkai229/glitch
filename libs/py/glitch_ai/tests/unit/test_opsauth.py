from __future__ import annotations

import hashlib
import json
import time
import uuid
from pathlib import Path
from typing import Any

import httpx
import jwt
import pytest
import respx
from cryptography.hazmat.primitives.asymmetric import rsa
from jwt.algorithms import RSAAlgorithm

from glitch_ai.auth.opsauth import OpsDenial, OpsError, OpsIntrospector, OpsVerifier, authorize, granted
from glitch_ai.gen.ops_catalog import POLICY_VERSION, SOURCE_SHA256

ISS = "https://auth.glitch.test/ops"
JWKS = "http://identity.test/internal/v1/ops/jwks"
INTRO = "http://identity.test/internal/v1/ops/introspect"
KEY = rsa.generate_private_key(public_exponent=65537, key_size=2048)
STAFF = uuid.UUID("01938000-0000-7000-8000-000000000001")
SID = uuid.UUID("01938000-0000-7000-8000-0000000000aa")
NOW = int(time.time())


def _jwks() -> dict[str, Any]:
    jwk = json.loads(RSAAlgorithm.to_jwk(KEY.public_key()))
    jwk.update(kid="k1", use="sig", alg="RS256")
    return {"keys": [jwk]}


def _token(**over: Any) -> str:
    c: dict[str, Any] = {
        "iss": ISS,
        "aud": "glitch-ops",
        "client_id": "glitch-ops",
        "token_use": "ops_access",
        "sub": str(STAFF),
        "sid": str(SID),
        "roles": ["BILLING_OPS"],
        "perm_ver": 1,
        "auth_time": NOW - 3600,
        "mfa_at": NOW - 60,
        "amr": ["pwd", "otp"],
        "iat": NOW,
        "exp": NOW + 300,
    }
    c.update(over)
    for k in [k for k, v in c.items() if v is None]:
        del c[k]
    return jwt.encode(c, KEY, algorithm="RS256", headers={"kid": "k1"})


def _decision(**over: Any) -> dict[str, Any]:
    d: dict[str, Any] = {
        "active": True,
        "allowed": True,
        "staff_id": str(STAFF),
        "roles": ["BILLING_OPS"],
        "policy_version": 1,
        "mfa_at": NOW - 60,
        "linked_user_id": None,
    }
    d.update(over)
    return d


INACTIVE, DENIED = "session_inactive", "permission_denied"
WRITE = {"x-glitch-ops-reason": "PROVIDER_FAILURE", "idempotency-key": "retry-0001"}


def _h(tok: str, **extra: str) -> dict[str, str]:
    return {"authorization": "Bearer " + tok, **extra}


def test_catalogue_is_fresh() -> None:
    root = Path(__file__).resolve().parents[5]
    raw = (root / "contracts" / "ops" / "permissions.yaml").read_bytes().replace(b"\r\n", b"\n")
    assert hashlib.sha256(raw).hexdigest() == SOURCE_SHA256, "run tools/ops-perms-gen.py"
    assert POLICY_VERSION >= 1
    assert granted(["BILLING_OPS"], "payment.refund.retry")
    assert not granted(["PLATFORM_ADMIN"], "payment.refund.retry")


@pytest.fixture
def verifier() -> OpsVerifier:
    return OpsVerifier(ISS, JWKS, "internal-key")


@respx.mock
async def test_read_needs_no_introspection(verifier: OpsVerifier) -> None:
    route = respx.get(JWKS).mock(return_value=httpx.Response(200, json=_jwks()))
    p = await authorize("payment.intent.read", _h(_token()), verifier, None)
    assert p.claims.staff_id == STAFF and p.decision is None
    assert route.calls[0].request.headers["x-glitch-internal-key"] == "internal-key"


@respx.mock
async def test_write_introspects_and_caches(verifier: OpsVerifier) -> None:
    respx.get(JWKS).mock(return_value=httpx.Response(200, json=_jwks()))
    intro = respx.post(INTRO).mock(return_value=httpx.Response(200, json=_decision()))
    i = OpsIntrospector(INTRO, "internal-key")
    for _ in range(3):
        p = await authorize("payment.refund.retry", _h(_token(), **WRITE), verifier, i)
    assert p.reason_code == "PROVIDER_FAILURE" and p.decision is not None
    assert intro.call_count == 1


@respx.mock
@pytest.mark.parametrize(
    "token",
    [
        _token(token_use="access"),
        _token(aud="glitch-web"),
        _token(client_id="glitch-web"),
        _token(iss="https://auth.glitch.test"),
        _token(exp=NOW - 120),
        _token(sid=None),
        _token(roles=["GOD"]),
        _token(perm_ver=None),
        "garbage",
        jwt.encode({"sub": "x"}, "s" * 32, algorithm="HS256", headers={"kid": "k1"}),
    ],
)
async def test_bad_tokens_are_401(verifier: OpsVerifier, token: str) -> None:
    respx.get(JWKS).mock(return_value=httpx.Response(200, json=_jwks()))
    with pytest.raises(OpsError) as e:
        await authorize("payment.intent.read", _h(token), verifier, None)
    assert e.value.status == 401


@respx.mock
async def test_jwks_down_is_503(verifier: OpsVerifier) -> None:
    respx.get(JWKS).mock(return_value=httpx.Response(500))
    with pytest.raises(OpsError) as e:
        await authorize("payment.intent.read", _h(_token()), verifier, None)
    assert e.value.status == 503


@respx.mock
@pytest.mark.parametrize(
    ("perm", "tok", "headers", "decision", "status", "code"),
    [
        ("payment.refund.retry", {"roles": ["SUPPORT"]}, WRITE, _decision(), 403, "permission_denied"),
        (
            "payment.refund.retry",
            {},
            WRITE,
            _decision(active=False, allowed=False, denied_reason=INACTIVE),
            401,
            INACTIVE,
        ),
        ("payment.refund.retry", {}, WRITE, _decision(allowed=False, denied_reason=DENIED), 403, DENIED),
        ("payment.refund.retry", {}, WRITE, _decision(mfa_at=NOW - 600), 403, "step_up_required"),
        ("payment.refund.retry", {}, {"idempotency-key": "retry-0001"}, _decision(), 400, "reason_required"),
        ("payment.refund.retry", {}, {"x-glitch-ops-reason": "INCIDENT"}, _decision(), 400, "idempotency_key_required"),
        ("payment.refund.manual_settle", {}, WRITE, _decision(), 403, "approval_required"),
        ("payment.refund.retry", {"perm_ver": POLICY_VERSION + 1}, WRITE, _decision(), 503, "policy_outdated"),
    ],
)
async def test_refusals(
    verifier: OpsVerifier,
    perm: str,
    tok: dict[str, Any],
    headers: dict[str, str],
    decision: dict[str, Any],
    status: int,
    code: str,
) -> None:
    respx.get(JWKS).mock(return_value=httpx.Response(200, json=_jwks()))
    respx.post(INTRO).mock(return_value=httpx.Response(200, json=decision))
    with pytest.raises(OpsError) as e:
        await authorize(perm, _h(_token(**tok), **headers), verifier, OpsIntrospector(INTRO, "k"))
    assert (e.value.status, e.value.code) == (status, code)
    if code == "approval_required":
        assert e.value.extra["approval_template"]["approved_by"] == "payment.refund.approve"


@respx.mock
async def test_identity_down_is_503(verifier: OpsVerifier) -> None:
    respx.get(JWKS).mock(return_value=httpx.Response(200, json=_jwks()))
    respx.post(INTRO).mock(side_effect=httpx.ConnectError("down"))
    with pytest.raises(OpsError) as e:
        await authorize("payment.refund.retry", _h(_token(), **WRITE), verifier, OpsIntrospector(INTRO, "k"))
    assert e.value.status == 503


def test_unknown_permission_is_a_programming_error() -> None:
    with pytest.raises(ValueError):
        import asyncio

        asyncio.run(authorize("payment.refund.typo", {}, OpsVerifier(ISS, JWKS, "k"), None))


@respx.mock
async def test_refusals_are_reported_to_on_deny(verifier: OpsVerifier) -> None:
    respx.get(JWKS).mock(return_value=httpx.Response(200, json=_jwks()))
    seen: list[OpsDenial] = []

    async def record(d: OpsDenial) -> None:
        seen.append(d)

    case = "01938000-0000-7000-8000-0000000000cc"
    with pytest.raises(OpsError):
        await authorize(
            "payment.refund.retry",
            _h(_token(roles=["SUPPORT"]), **WRITE, **{"x-glitch-case-id": case}),
            verifier,
            None,
            on_deny=record,
        )
    with pytest.raises(OpsError):
        await authorize(
            "payment.intent.read", _h(_token(), **{"x-glitch-case-id": "x"}), verifier, None, on_deny=record
        )
    assert [d.reason for d in seen] == ["permission_denied", "invalid_header"]
    assert seen[0].staff_id == STAFF and str(seen[0].case_id) == case
    assert seen[0].reason_code == "PROVIDER_FAILURE"


@respx.mock
async def test_unavailable_authority_is_not_a_denial(verifier: OpsVerifier) -> None:
    respx.get(JWKS).mock(return_value=httpx.Response(200, json=_jwks()))
    respx.post(INTRO).mock(side_effect=httpx.ConnectError("down"))
    seen: list[OpsDenial] = []

    async def record(d: OpsDenial) -> None:
        seen.append(d)

    with pytest.raises(OpsError):
        await authorize(
            "payment.refund.retry", _h(_token(), **WRITE), verifier, OpsIntrospector(INTRO, "k"), on_deny=record
        )
    assert seen == []


@respx.mock
async def test_approval_id_is_not_trusted_without_a_claim(verifier: OpsVerifier) -> None:
    respx.get(JWKS).mock(return_value=httpx.Response(200, json=_jwks()))
    respx.post(INTRO).mock(return_value=httpx.Response(200, json=_decision()))
    headers = {**WRITE, "x-glitch-approval-id": str(uuid.uuid4())}
    with pytest.raises(OpsError) as e:
        await authorize("payment.refund.manual_settle", _h(_token(), **headers), verifier, OpsIntrospector(INTRO, "k"))
    assert e.value.status == 503


@respx.mock
async def test_small_rsa_keys_are_ignored() -> None:
    small = rsa.generate_private_key(public_exponent=65537, key_size=1024)  # noqa: S505 - the weak key under test
    jwk = json.loads(RSAAlgorithm.to_jwk(small.public_key()))
    jwk.update(kid="k1", use="sig", alg="RS256")
    respx.get(JWKS).mock(return_value=httpx.Response(200, json={"keys": [jwk]}))
    tok = jwt.encode(
        jwt.decode(_token(), options={"verify_signature": False}), small, algorithm="RS256", headers={"kid": "k1"}
    )
    with pytest.raises(OpsError) as e:
        await authorize("payment.intent.read", _h(tok), OpsVerifier(ISS, JWKS, "internal-key"), None)
    assert e.value.status in (401, 503)
