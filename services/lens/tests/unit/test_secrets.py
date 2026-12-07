"""Repo content secret scan (review P2): hard credentials skip the file,
generic assignments and URL passwords are redacted, references are kept."""

from __future__ import annotations

import pytest

from lens.domain.secrets import REDACTED, has_hard_secret, redact

AWS = "AKIA" + "ABCDEFGHIJKLMNOP"
GH = "ghp_" + "a" * 36
PEM = "-----BEGIN RSA " + "PRIVATE KEY-----\nMIIE..."
JWT = "eyJ" + "hbGciOiJIUzI1NiJ9" + ".eyJ" + "zdWIiOiIxMjM0NTY3ODkwIn0" + ".abcdefghijklmnop"


@pytest.mark.parametrize(
    "text",
    [
        f"aws_key: {AWS}",
        f"token={GH}",
        PEM,
        f"Authorization: Bearer {JWT}",
        '{"type": "service_account", "private_key": "-----BEGIN',
    ],
)
def test_hard_secrets_are_detected(text: str) -> None:
    assert has_hard_secret(text)


@pytest.mark.parametrize(
    "text", ["# How to rotate the AWS key", "Use `gh auth login` first", "ghp_short", "AKIA is a prefix"]
)
def test_plain_docs_are_not_hard_secrets(text: str) -> None:
    assert not has_hard_secret(text)


def test_assignments_and_url_passwords_are_redacted() -> None:
    src = (
        "db:\n  password: s3cr3t-Value-99\n"
        'API_KEY = "0123456789abcdef"\n'
        "DATABASE_URL=postgres://app:hunter2hunter@db:5432/x\n"
        "client_secret: abcdEFGH1234\n"
    )
    out, n = redact(src)
    assert n == 4
    for leaked in ("s3cr3t-Value-99", "0123456789abcdef", "hunter2hunter", "abcdEFGH1234"):
        assert leaked not in out
    assert out.count(REDACTED) == 4
    assert "postgres://app:" in out and "@db:5432/x" in out


@pytest.mark.parametrize(
    "text",
    [
        "password: ${DB_PASSWORD}",
        "api_key: <your-api-key>",
        "secret = os.environ['SECRET']",
        "password: changeme",
        "DATABASE_URL=postgres://app:<local-db-password>@db/x",
        "The password must be at least 12 characters.",
    ],
)
def test_references_and_prose_are_kept(text: str) -> None:
    out, n = redact(text)
    assert n == 0 and out == text
