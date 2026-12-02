"""Logging contract (GL-ADR-061): schema, correlation ids, redaction."""

from __future__ import annotations

import json
import logging

from glitch_ai import telemetry


def _line(record_msg: str, **extra: object) -> dict:
    rec = logging.LogRecord("search", logging.WARNING, __file__, 1, record_msg, None, None)
    for k, v in extra.items():
        setattr(rec, k, v)
    return json.loads(telemetry.JsonFormatter().format(rec))


def test_contract_fields_and_correlation() -> None:
    telemetry._identity.update(service="search", unit="indexer")
    tid, sid = "4bf92f3577b34da6a3ce929d0e0e4736", "00f067aa0ba902b7"
    token = telemetry.bind_context(f"00-{tid}-{sid}-01", "req-12345678", "01a2-evt-0001")
    try:
        out = _line("sqs delete failed", count=3)
    finally:
        telemetry.reset_context(token)
    assert out["level"] == "WARN" and out["msg"] == "sqs delete failed"
    assert out["service"] == "search" and out["unit"] == "indexer" and out["time"].endswith("Z")
    assert out["trace_id"] == tid and out["span_id"] == sid
    assert out["request_id"] == out["correlation_id"] == "req-12345678"
    assert out["causation_id"] == "01a2-evt-0001" and out["count"] == 3
    assert "trace_id" not in _line("outside a request")


def test_invalid_ids_are_not_trusted() -> None:
    token = telemetry.bind_context("garbage", "bad id with spaces\n")
    try:
        out = _line("x")
    finally:
        telemetry.reset_context(token)
    assert "trace_id" not in out
    assert out["request_id"] != "bad id with spaces\n" and len(out["request_id"]) == 36


def test_secrets_are_redacted() -> None:
    jwt = "eyJ" + "a" * 12 + "." + "eyJ" + "b" * 12 + "." + "c" * 16
    hook = "https://hooks." + "slack.com/services/T0/B0/" + "z" * 8
    out = _line(
        "upstream said " + jwt,
        access_token="t-1",
        prompt="what is my password",
        note="see " + hook,
        token_count=12,
        nested={"refresh_token": "r-1", "event_id": "e-1"},
    )
    text = json.dumps(out)
    for leak in (jwt, "t-1", "what is my password", hook, "r-1"):
        assert leak not in text
    assert out["token_count"] == 12 and out["nested"]["event_id"] == "e-1"
