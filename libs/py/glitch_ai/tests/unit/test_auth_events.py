from __future__ import annotations

import json
import time
from typing import Any

import httpx
import jwt
import pytest
import respx
from cryptography.hazmat.primitives.asymmetric import rsa
from jwt.algorithms import RSAAlgorithm

from glitch_ai.auth.verifier import (
    AuthUnavailable,
    Claims,
    ForwardAuthMismatch,
    InvalidToken,
    JWKSVerifier,
    MissingToken,
    check_forward_headers,
)
from glitch_ai.events.sqs import SqsConfig, parse_envelope

ISS = "https://cognito-idp.ap-southeast-1.amazonaws.com/pool"
JWKS = "https://cognito.test/jwks.json"
KEY = rsa.generate_private_key(public_exponent=65537, key_size=2048)
OTHER = rsa.generate_private_key(public_exponent=65537, key_size=2048)


def _jwks() -> dict[str, Any]:
    jwk = json.loads(RSAAlgorithm.to_jwk(KEY.public_key()))
    jwk.update(kid="k1", use="sig", alg="RS256")
    return {"keys": [jwk]}


def _token(key: Any = KEY, alg: str = "RS256", **over: Any) -> str:
    claims = {"sub": "s1", "iss": ISS, "token_use": "access", "client_id": "web", "exp": int(time.time()) + 300}
    claims.update(over)
    return jwt.encode(claims, key, algorithm=alg, headers={"kid": "k1"})


@pytest.fixture
def verifier() -> JWKSVerifier:
    return JWKSVerifier(ISS, "web", JWKS)


@respx.mock
async def test_valid_access_token(verifier: JWKSVerifier) -> None:
    respx.get(JWKS).mock(return_value=httpx.Response(200, json=_jwks()))
    c = await verifier.verify("Bearer " + _token())
    assert c == Claims(subject="s1", issuer=ISS, client_id="web", token_use="access")


@respx.mock
@pytest.mark.parametrize(
    "token",
    [
        _token(token_use="id"),
        _token(client_id="other"),
        _token(iss="https://evil.example/pool"),
        _token(exp=int(time.time()) - 10),
        _token(key=OTHER),
        _token(key="secret-hs", alg="HS256"),
        "not-a-jwt",
    ],
)
async def test_rejected_tokens(verifier: JWKSVerifier, token: str) -> None:
    respx.get(JWKS).mock(return_value=httpx.Response(200, json=_jwks()))
    with pytest.raises(InvalidToken):
        await verifier.verify("Bearer " + token)


async def test_missing_token(verifier: JWKSVerifier) -> None:
    with pytest.raises(MissingToken):
        await verifier.verify(None)


@respx.mock
async def test_jwks_down_is_503(verifier: JWKSVerifier) -> None:
    respx.get(JWKS).mock(return_value=httpx.Response(500))
    with pytest.raises(AuthUnavailable) as e:
        await verifier.verify("Bearer " + _token())
    assert e.value.status == 503


def test_forward_header_mismatch() -> None:
    c = Claims(subject="s1", issuer=ISS, client_id="web", token_use="access")
    check_forward_headers(c, {"x-glitch-subject": "s1"})
    check_forward_headers(c, {})
    with pytest.raises(ForwardAuthMismatch):
        check_forward_headers(c, {"x-glitch-subject": "someone-else"})


def test_envelope_parsing() -> None:
    ok = parse_envelope(
        json.dumps(
            {
                "event_id": "e1",
                "event_type": "message.created",
                "schema_version": 1,
                "occurred_at": "2026-11-22T10:00:00Z",
                "payload": {"id": "m1"},
            }
        )
    )
    assert ok is not None and ok.payload["id"] == "m1"
    assert parse_envelope("{bad json") is None
    assert (
        parse_envelope(json.dumps({"event_id": "e", "event_type": "x", "schema_version": 2, "occurred_at": "t"}))
        is None
    )


def test_sqs_endpoint_must_be_local() -> None:
    base = dict(
        queue_url="http://127.0.0.1:4566/000000000000/q",
        region="ap-southeast-1",
        access_key_id="test",
        secret_access_key="test",
    )
    SqsConfig(endpoint="http://127.0.0.1:4566", **base).validate()
    with pytest.raises(ValueError):
        SqsConfig(endpoint="https://sqs.ap-southeast-1.amazonaws.com", **base).validate()
