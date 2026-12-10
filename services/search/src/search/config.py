"""Search configuration from the environment (fail fast on invalid values).

`tools/run-all.ps1` exports services/search/.env into the process; running a
command by hand loads the same file when present.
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
        value = value.strip().strip('"').strip("'")
        os.environ.setdefault(key.strip(), value)


def _req(name: str) -> str:
    v = os.environ.get(name, "").strip()
    if not v:
        raise RuntimeError(f"{name} is required")
    return v


def _int(name: str, default: int) -> int:
    raw = os.environ.get(name, "").strip()
    return int(raw) if raw else default


def _float(name: str, default: float) -> float:
    raw = os.environ.get(name, "").strip()
    return float(raw) if raw else default


@dataclass(frozen=True)
class Settings:
    port: int
    metrics_port: int
    indexer_metrics_port: int
    chunker_metrics_port: int
    database_url: str
    redis_url: str
    es_url: str
    es_username: str
    es_password: str
    es_shards: int
    auth_issuer: str
    auth_client_id: str
    jwks_url: str
    identity_grpc_addr: str
    identity_internal_key: str
    community_grpc_addr: str
    community_internal_key: str
    messaging_url: str
    messaging_internal_key: str
    internal_key: str
    sqs_queue_url: str
    sqs_endpoint: str
    sqs_region: str
    sqs_access_key_id: str
    sqs_secret_access_key: str
    ai_profiles_path: str
    ai_monthly_token_cap: int
    timezone: str
    chunk_debounce_s: int
    chunk_poll_s: float
    lens_url: str
    lens_internal_key: str
    sqs_lens_queue_url: str
    lens_indexer_metrics_port: int
    lens_hybrid: bool
    log_level: str

    @classmethod
    def from_env(cls) -> Settings:
        load_dotenv()
        internal = _req("SEARCH_INTERNAL_API_KEY")
        if len(internal) < 32:
            raise RuntimeError("SEARCH_INTERNAL_API_KEY must be at least 32 characters")
        issuer = _req("AUTH_ISSUER")
        if not issuer.startswith("https://"):
            raise RuntimeError("AUTH_ISSUER must be an https URL")
        return cls(
            port=_int("PORT", 8090),
            metrics_port=_int("METRICS_PORT", 9190),
            indexer_metrics_port=_int("INDEXER_METRICS_PORT", 9290),
            chunker_metrics_port=_int("CHUNKER_METRICS_PORT", 9390),
            database_url=_req("DATABASE_URL"),
            redis_url=os.environ.get("REDIS_URL", "redis://127.0.0.1:6379"),
            es_url=os.environ.get("ES_URL", "http://127.0.0.1:9200"),
            es_username=os.environ.get("ES_USERNAME", "elastic"),
            es_password=_req("ES_PASSWORD"),
            es_shards=_int("ES_SHARDS", 3),
            auth_issuer=issuer,
            auth_client_id=_req("AUTH_CLIENT_ID"),
            jwks_url=_req("JWKS_URL"),
            identity_grpc_addr=_req("IDENTITY_GRPC_ADDR"),
            identity_internal_key=_req("IDENTITY_INTERNAL_API_KEY"),
            community_grpc_addr=_req("COMMUNITY_GRPC_ADDR"),
            community_internal_key=_req("COMMUNITY_INTERNAL_API_KEY"),
            messaging_url=os.environ.get("MESSAGING_INTERNAL_URL", "http://127.0.0.1:8083"),
            messaging_internal_key=_req("MESSAGING_INTERNAL_API_KEY"),
            internal_key=internal,
            sqs_queue_url=os.environ.get("SQS_QUEUE_URL", ""),
            sqs_endpoint=os.environ.get("SQS_ENDPOINT", "http://127.0.0.1:4566"),
            sqs_region=os.environ.get("SQS_REGION", "ap-southeast-1"),
            sqs_access_key_id=os.environ.get("SQS_ACCESS_KEY_ID", "test"),
            sqs_secret_access_key=os.environ.get("SQS_SECRET_ACCESS_KEY", "test"),
            ai_profiles_path=os.environ.get("AI_PROFILES_PATH", str(SERVICE_ROOT / "config" / "ai-profiles.yaml")),
            ai_monthly_token_cap=_int("AI_MONTHLY_TOKEN_CAP", 2_000_000),
            timezone=os.environ.get("SEARCH_TIMEZONE", "Asia/Ho_Chi_Minh"),
            chunk_debounce_s=_int("CHUNK_DEBOUNCE_SECONDS", 120),
            chunk_poll_s=_float("CHUNK_POLL_SECONDS", 30.0),
            # Lens (AI-9): chunks are read from Lens; its events come on their own queue.
            lens_url=os.environ.get("LENS_INTERNAL_URL", "http://127.0.0.1:8100"),
            lens_internal_key=os.environ.get("LENS_INTERNAL_API_KEY", "").strip(),
            sqs_lens_queue_url=os.environ.get("SQS_LENS_QUEUE_URL", ""),
            lens_indexer_metrics_port=_int("LENS_INDEXER_METRICS_PORT", 9490),
            # GL-ADR-067 kill switch: "off" = Lens BM25 only (vectors are neither written nor queried).
            lens_hybrid=os.environ.get("LENS_HYBRID", "on").strip().lower() not in ("off", "0", "false"),
            log_level=os.environ.get("LOG_LEVEL", "INFO"),
        )
