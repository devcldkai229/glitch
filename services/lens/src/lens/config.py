"""Lens configuration from the environment (fail fast on invalid values).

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


def _int(name: str, default: int, lo: int, hi: int) -> int:
    raw = os.environ.get(name, "").strip()
    v = int(raw) if raw else default
    if not lo <= v <= hi:
        raise RuntimeError(f"{name} must be between {lo} and {hi}")
    return v


def _flag(name: str, default: bool) -> bool:
    raw = os.environ.get(name, "").strip().lower()
    return default if not raw else raw not in ("0", "false", "no", "off")


def _key(name: str) -> str:
    """Internal keys: empty (the dependency answers 503) or a generated secret."""
    v = os.environ.get(name, "").strip()
    if v and (v.startswith("<") or len(v) < 32):
        raise RuntimeError(f"{name} must be a generated secret of at least 32 characters")
    return v


@dataclass(frozen=True)
class Budgets:
    """GL-ADR-066 Q8: hard caps per workload (0 = unlimited)."""

    ask_tokens_month: int
    ocr_pages_day: int
    parse_files_day: int
    sync_requests_hour: int


def _url(name: str, default: str = "") -> str:
    v = os.environ.get(name, "").strip() or default
    if v and not v.startswith(("https://", "http://127.0.0.1", "http://localhost")):
        raise RuntimeError(f"{name} must be an https URL (http only on localhost)")
    return v


@dataclass(frozen=True)
class GitHubSettings:
    """GitHub App (plan §3.3). The owner sets these in the service env; the
    private key stays in a file outside the repo. All empty = GitHub off."""

    app_id: str
    app_slug: str
    client_id: str
    client_secret: str
    key_file: str
    redirect_uri: str
    webhook_secret: str
    poll_s: int
    api_url: str
    web_url: str

    @property
    def oauth_ready(self) -> bool:
        return bool(self.client_id and self.client_secret and self.redirect_uri)

    @property
    def app_ready(self) -> bool:
        return bool(self.app_id and self.key_file)

    @classmethod
    def from_env(cls) -> GitHubSettings:
        g = cls(
            app_id=os.environ.get("LENS_GITHUB_APP_ID", "").strip(),
            app_slug=os.environ.get("LENS_GITHUB_APP_SLUG", "").strip(),
            client_id=os.environ.get("LENS_GITHUB_CLIENT_ID", "").strip(),
            client_secret=os.environ.get("LENS_GITHUB_CLIENT_SECRET", "").strip(),
            key_file=os.environ.get("LENS_GITHUB_APP_KEY_FILE", "").strip(),
            redirect_uri=_url("LENS_GITHUB_REDIRECT_URI"),
            webhook_secret=_key("LENS_GITHUB_WEBHOOK_SECRET"),
            poll_s=_int("LENS_GITHUB_POLL_S", 600, 60, 86_400),
            api_url=_url("LENS_GITHUB_API_URL", "https://api.github.com"),
            web_url=_url("LENS_GITHUB_WEB_URL", "https://github.com"),
        )
        if g.client_secret.startswith("<") or g.app_id.startswith("<"):
            raise RuntimeError("LENS_GITHUB_* still holds a placeholder")
        if g.key_file and not Path(g.key_file).is_file():
            raise RuntimeError("LENS_GITHUB_APP_KEY_FILE does not point to a file")
        return g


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
    community_url: str
    messaging_url: str
    messaging_lens_key: str
    lens_internal_key: str
    search_url: str
    search_internal_key: str
    sns_endpoint: str
    sns_region: str
    sns_topic_arn: str
    sns_access_key_id: str
    sns_secret_access_key: str
    sqs_ingest_queue_url: str
    sqs_endpoint: str
    sqs_region: str
    sqs_access_key_id: str
    sqs_secret_access_key: str
    discovery_reconcile_s: int
    ai_profiles_path: str
    budgets: Budgets
    github: GitHubSettings
    parse_timeout_s: int
    enabled: bool
    log_level: str

    @classmethod
    def from_env(cls) -> Settings:
        load_dotenv()
        issuer = _req("AUTH_ISSUER")
        ingest_queue = os.environ.get("SQS_LENS_INGEST_QUEUE_URL", "").strip()
        if not issuer.startswith("https://"):
            raise RuntimeError("AUTH_ISSUER must be an https URL")
        return cls(
            port=_int("PORT", 8100, 1, 65535),
            metrics_port=_int("METRICS_PORT", 9195, 1, 65535),
            worker_metrics_port=_int("WORKER_METRICS_PORT", 9295, 1, 65535),
            database_url=_req("DATABASE_URL"),
            redis_url=os.environ.get("REDIS_URL", "redis://127.0.0.1:6379"),
            auth_issuer=issuer,
            auth_client_id=_req("AUTH_CLIENT_ID"),
            jwks_url=_req("JWKS_URL"),
            identity_grpc_addr=_req("IDENTITY_GRPC_ADDR"),
            identity_internal_key=_req("IDENTITY_INTERNAL_API_KEY"),
            community_grpc_addr=_req("COMMUNITY_GRPC_ADDR"),
            community_internal_key=_req("COMMUNITY_INTERNAL_API_KEY"),
            community_url=os.environ.get("COMMUNITY_INTERNAL_URL", "http://127.0.0.1:8082"),
            messaging_url=os.environ.get("MESSAGING_INTERNAL_URL", "http://127.0.0.1:8083"),
            messaging_lens_key=_key("MESSAGING_LENS_KEY"),
            # Search reads chunks with this key (contracts/events-lens.md).
            lens_internal_key=_key("LENS_INTERNAL_API_KEY"),
            # Quick Ask retrieves through Search (messages + Lens chunks, one ACL).
            search_url=os.environ.get("SEARCH_INTERNAL_URL", "http://127.0.0.1:8090"),
            search_internal_key=_key("SEARCH_INTERNAL_API_KEY"),
            sns_endpoint=os.environ.get("SNS_ENDPOINT", ""),
            sns_region=os.environ.get("SNS_REGION", "ap-southeast-1"),
            sns_topic_arn=os.environ.get("SNS_TOPIC_ARN", ""),
            sns_access_key_id=os.environ.get("SNS_ACCESS_KEY_ID", "test"),
            sns_secret_access_key=os.environ.get("SNS_SECRET_ACCESS_KEY", "test"),
            # message.created / deleted, channel and community lifecycle (S1):
            # empty = no event consumer, discovery polls every channel each minute.
            sqs_ingest_queue_url=ingest_queue,
            sqs_endpoint=os.environ.get("SQS_ENDPOINT", "http://127.0.0.1:4566"),
            sqs_region=os.environ.get("SQS_REGION", "ap-southeast-1"),
            sqs_access_key_id=os.environ.get("SQS_ACCESS_KEY_ID", "test"),
            sqs_secret_access_key=os.environ.get("SQS_SECRET_ACCESS_KEY", "test"),
            # With events, the scan of a quiet channel is only a reconciliation.
            discovery_reconcile_s=_int("LENS_DISCOVERY_RECONCILE_S", 900 if ingest_queue else 60, 30, 86_400),
            ai_profiles_path=os.environ.get("AI_PROFILES_PATH", str(SERVICE_ROOT / "config" / "ai-profiles.yaml")),
            budgets=Budgets(
                ask_tokens_month=_int("LENS_BUDGET_ASK_TOKENS_MONTH", 300_000, 0, 100_000_000),
                ocr_pages_day=_int("LENS_BUDGET_OCR_PAGES_DAY", 500, 0, 1_000_000),
                parse_files_day=_int("LENS_BUDGET_PARSE_FILES_DAY", 200, 0, 1_000_000),
                sync_requests_hour=_int("LENS_BUDGET_SYNC_REQUESTS_HOUR", 2_000, 0, 5_000),
            ),
            github=GitHubSettings.from_env(),
            parse_timeout_s=_int("LENS_PARSE_TIMEOUT_S", 60, 5, 600),
            # Kill switch: false stops discovery, parsing and sync; the API keeps
            # serving settings and the purge keeps running.
            enabled=_flag("LENS_ENABLED", True),
            log_level=os.environ.get("LOG_LEVEL", "INFO"),
        )
