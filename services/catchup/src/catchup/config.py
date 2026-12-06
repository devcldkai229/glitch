"""Catch-up configuration from the environment (fail fast on invalid values).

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
    messaging_internal_key: str
    sns_endpoint: str
    sns_region: str
    sns_topic_arn: str
    sns_access_key_id: str
    sns_secret_access_key: str
    ai_profiles_path: str
    segment_language: str
    warm_interval_s: int
    warm_budget: int
    enabled: bool
    log_level: str

    @classmethod
    def from_env(cls) -> Settings:
        load_dotenv()
        issuer = _req("AUTH_ISSUER")
        if not issuer.startswith("https://"):
            raise RuntimeError("AUTH_ISSUER must be an https URL")
        warm = _int("CATCHUP_WARM_INTERVAL_S", 60)
        if not 10 <= warm <= 3600:
            raise RuntimeError("CATCHUP_WARM_INTERVAL_S must be between 10 and 3600")
        budget = _int("CATCHUP_WARM_BUDGET", 20)
        if not 0 <= budget <= 500:
            raise RuntimeError("CATCHUP_WARM_BUDGET must be between 0 and 500")
        lang = os.environ.get("CATCHUP_SEGMENT_LANGUAGE", "vi").strip() or "vi"
        if lang not in ("vi", "en"):
            raise RuntimeError("CATCHUP_SEGMENT_LANGUAGE must be vi or en")
        return cls(
            port=_int("PORT", 8089),
            metrics_port=_int("METRICS_PORT", 9189),
            worker_metrics_port=_int("WORKER_METRICS_PORT", 9289),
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
            messaging_internal_key=_req("MESSAGING_INTERNAL_API_KEY"),
            sns_endpoint=os.environ.get("SNS_ENDPOINT", ""),
            sns_region=os.environ.get("SNS_REGION", "ap-southeast-1"),
            sns_topic_arn=os.environ.get("SNS_TOPIC_ARN", ""),
            sns_access_key_id=os.environ.get("SNS_ACCESS_KEY_ID", "test"),
            sns_secret_access_key=os.environ.get("SNS_SECRET_ACCESS_KEY", "test"),
            ai_profiles_path=os.environ.get("AI_PROFILES_PATH", str(SERVICE_ROOT / "config" / "ai-profiles.yaml")),
            segment_language=lang,
            warm_interval_s=warm,
            warm_budget=budget,
            # Kill switch: false stops the warmer and daily digests (no model
            # calls in the background); the API keeps answering.
            enabled=_flag("CATCHUP_ENABLED", True),
            log_level=os.environ.get("LOG_LEVEL", "INFO"),
        )
