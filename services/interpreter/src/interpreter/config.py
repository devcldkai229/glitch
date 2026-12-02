"""Interpreter configuration from the environment (fail fast on invalid values).

`tools/run-all.ps1` exports services/interpreter/.env into the process; a
command run by hand loads the same file when present.
"""

from __future__ import annotations

import os
from dataclasses import dataclass
from pathlib import Path

SERVICE_ROOT = Path(__file__).resolve().parents[2]


def load_dotenv(path: Path = SERVICE_ROOT / ".env") -> None:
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


@dataclass(frozen=True)
class Settings:
    port: int
    metrics_port: int
    worker_metrics_port: int
    database_url: str
    redis_url: str
    cognito_issuer: str
    cognito_client_id: str
    jwks_url: str
    identity_grpc_addr: str
    identity_internal_key: str
    identity_url: str
    community_grpc_addr: str
    community_internal_key: str
    messaging_url: str
    media_url: str
    media_internal_key: str
    ai_profiles_path: str
    stt_model: str
    stt_device: str
    stt_compute_type: str
    stt_threads: int
    worker_max_sessions: int
    log_level: str

    @classmethod
    def from_env(cls) -> Settings:
        load_dotenv()
        issuer = _req("COGNITO_ISSUER")
        if not issuer.startswith("https://"):
            raise RuntimeError("COGNITO_ISSUER must be an https URL")
        return cls(
            port=_int("PORT", 8097),
            metrics_port=_int("METRICS_PORT", 9197),
            worker_metrics_port=_int("WORKER_METRICS_PORT", 9297),
            database_url=_req("DATABASE_URL"),
            redis_url=os.environ.get("REDIS_URL", "redis://127.0.0.1:6379"),
            cognito_issuer=issuer,
            cognito_client_id=_req("COGNITO_CLIENT_ID"),
            jwks_url=_req("JWKS_URL"),
            identity_grpc_addr=_req("IDENTITY_GRPC_ADDR"),
            identity_internal_key=_req("IDENTITY_INTERNAL_API_KEY"),
            identity_url=os.environ.get("IDENTITY_INTERNAL_URL", "http://127.0.0.1:8081"),
            community_grpc_addr=_req("COMMUNITY_GRPC_ADDR"),
            community_internal_key=_req("COMMUNITY_INTERNAL_API_KEY"),
            messaging_url=os.environ.get("MESSAGING_INTERNAL_URL", "http://127.0.0.1:8083"),
            media_url=os.environ.get("MEDIA_INTERNAL_URL", "http://127.0.0.1:8087"),
            media_internal_key=_req("MEDIA_INTERNAL_API_KEY"),
            ai_profiles_path=os.environ.get("AI_PROFILES_PATH", str(SERVICE_ROOT / "config" / "ai-profiles.yaml")),
            stt_model=os.environ.get("STT_MODEL", "small"),
            stt_device=os.environ.get("STT_DEVICE", "cpu"),
            stt_compute_type=os.environ.get("STT_COMPUTE_TYPE", "int8"),
            stt_threads=_int("STT_THREADS", 4),
            worker_max_sessions=_int("WORKER_MAX_SESSIONS", 2),
            log_level=os.environ.get("LOG_LEVEL", "INFO"),
        )
