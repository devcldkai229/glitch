"""Q&A configuration from the environment (fail fast on invalid values).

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
    messaging_bot_key: str
    search_url: str
    search_internal_key: str
    es_url: str
    es_username: str
    es_password: str
    es_shards: int
    ai_profiles_path: str
    poll_interval_s: int
    enabled: bool
    log_level: str

    @classmethod
    def from_env(cls) -> Settings:
        load_dotenv()
        issuer = _req("AUTH_ISSUER")
        if not issuer.startswith("https://"):
            raise RuntimeError("AUTH_ISSUER must be an https URL")
        read_key = _req("MESSAGING_INTERNAL_API_KEY")
        bot_key = _req("MESSAGING_BOT_KEY")
        if bot_key == read_key:
            raise RuntimeError("MESSAGING_BOT_KEY must differ from MESSAGING_INTERNAL_API_KEY")
        poll = _int("QA_POLL_INTERVAL_S", 10)
        if not 2 <= poll <= 300:
            raise RuntimeError("QA_POLL_INTERVAL_S must be between 2 and 300")
        return cls(
            port=_int("PORT", 8088),
            metrics_port=_int("METRICS_PORT", 9188),
            worker_metrics_port=_int("WORKER_METRICS_PORT", 9288),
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
            messaging_internal_key=read_key,
            messaging_bot_key=bot_key,
            search_url=os.environ.get("SEARCH_INTERNAL_URL", "http://127.0.0.1:8090"),
            search_internal_key=os.environ.get("SEARCH_INTERNAL_API_KEY", ""),
            es_url=os.environ.get("ES_URL", "http://127.0.0.1:9200"),
            es_username=os.environ.get("ES_USERNAME", "elastic"),
            es_password=os.environ.get("ES_PASSWORD", ""),
            es_shards=_int("ES_SHARDS", 1),
            ai_profiles_path=os.environ.get("AI_PROFILES_PATH", str(SERVICE_ROOT / "config" / "ai-profiles.yaml")),
            poll_interval_s=poll,
            # Kill switch: false stops detection and answering; the API, the
            # knowledge library and retracting public answers keep working.
            enabled=_flag("QA_ENABLED", True),
            log_level=os.environ.get("LOG_LEVEL", "INFO"),
        )
