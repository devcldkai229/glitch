"""Moderation configuration from the environment (fail fast on invalid values).

`tools/services.ps1` exports the service env file into the process; a command
run by hand loads the same file when present.
"""

from __future__ import annotations

import os
from dataclasses import dataclass
from pathlib import Path

SERVICE_ROOT = Path(__file__).resolve().parents[2]
ENV_FILE = SERVICE_ROOT / ("." + "env")


def load_dotenv(path: Path = ENV_FILE) -> None:
    """Minimal KEY=VALUE loader; existing environment variables win."""
    if not path.is_file():
        return
    for raw in path.read_text(encoding="utf8").splitlines():
        line = raw.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, _, value = line.partition("=")
        os.environ.setdefault(key.strip(), value.strip().strip('"').strip("'"))


def _req(name: str) -> str:
    v = os.environ.get(name, "").strip()
    if not v:
        raise RuntimeError(f"{name} is required")
    return v


def _int(name: str, default: int) -> int:
    raw = os.environ.get(name, "").strip()
    return int(raw) if raw else default


def _flag(name: str, default: bool) -> bool:
    raw = os.environ.get(name, "").strip().lower()
    return default if not raw else raw not in ("0", "false", "no", "off")


@dataclass(frozen=True)
class Settings:
    port: int
    metrics_port: int
    worker_metrics_port: int
    database_url: str
    redis_url: str
    auth_issuer: str
    auth_client_id: str
    jwks_url: str
    identity_grpc_addr: str
    identity_internal_key: str
    community_grpc_addr: str
    community_internal_key: str
    messaging_url: str
    messaging_moderation_key: str
    sqs_endpoint: str
    sqs_region: str
    sqs_queue_url: str
    sqs_access_key_id: str
    sqs_secret_access_key: str
    ai_profiles_path: str
    enabled: bool
    ai_enabled: bool
    log_level: str

    @classmethod
    def from_env(cls) -> Settings:
        load_dotenv()
        issuer = _req("AUTH_ISSUER")
        if not issuer.startswith("https://"):
            raise RuntimeError("AUTH_ISSUER must be an https URL")
        key = _req("MESSAGING_MODERATION_KEY")
        if len(key) < 32:
            raise RuntimeError("MESSAGING_MODERATION_KEY must be at least 32 characters")
        return cls(
            port=_int("PORT", 8101),
            metrics_port=_int("METRICS_PORT", 9201),
            worker_metrics_port=_int("WORKER_METRICS_PORT", 9301),
            database_url=_req("DATABASE_URL"),
            redis_url=os.environ.get("REDIS_URL", "redis://127.0.0.1:6379"),
            auth_issuer=issuer,
            auth_client_id=_req("AUTH_CLIENT_ID"),
            jwks_url=_req("JWKS_URL"),
            identity_grpc_addr=_req("IDENTITY_GRPC_ADDR"),
            identity_internal_key=_req("IDENTITY_INTERNAL_API_KEY"),
            community_grpc_addr=_req("COMMUNITY_GRPC_ADDR"),
            community_internal_key=_req("COMMUNITY_INTERNAL_API_KEY"),
            messaging_url=os.environ.get("MESSAGING_INTERNAL_URL", "http://127.0.0.1:8083"),
            messaging_moderation_key=key,
            sqs_endpoint=os.environ.get("SQS_ENDPOINT", "http://127.0.0.1:4566"),
            sqs_region=os.environ.get("SQS_REGION", "ap-southeast-1"),
            sqs_queue_url=os.environ.get("SQS_QUEUE_URL", "http://127.0.0.1:4566/000000000000/glitch-local-moderation"),
            sqs_access_key_id=os.environ.get("SQS_ACCESS_KEY_ID", "test"),
            sqs_secret_access_key=os.environ.get("SQS_SECRET_ACCESS_KEY", "test"),
            ai_profiles_path=os.environ.get("AI_PROFILES_PATH", str(SERVICE_ROOT / "config" / "ai-profiles.yaml")),
            # Kill switches (FR-066): off = messages are acknowledged unread;
            # AI off = the word and link rules still run.
            enabled=_flag("MODERATION_ENABLED", True),
            ai_enabled=_flag("MODERATION_AI_ENABLED", True),
            log_level=os.environ.get("LOG_LEVEL", "INFO"),
        )
