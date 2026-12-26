"""Dependency wiring (the Python counterpart of cmd/api/main.go)."""

from __future__ import annotations

import logging
from dataclasses import dataclass

from redis.asyncio import Redis

from glitch_ai.auth.verifier import JWKSVerifier
from glitch_ai.clients.community import GrpcCommunityAuthz
from glitch_ai.clients.identity import GrpcUserResolver
from glitch_ai.guard.budget import WorkloadBudget, WorkloadLimit
from glitch_ai.guard.ratelimit import RateLimiter
from glitch_ai.providers.registry import ProviderRegistry, RegistryConfig
from lens.adapters.outbound.clients import GuestVisibility, MessagingFiles, SearchRetrieve, SnsPublisher
from lens.adapters.outbound.github import GitHubClient, GitHubConfig
from lens.adapters.outbound.web import SafeFetcher
from lens.adapters.postgres.store import Store, create_pool
from lens.application.ask import AskService
from lens.application.github_connect import GithubConnect
from lens.application.service import LensService
from lens.application.sync import GithubSync
from lens.application.urls import UrlBindings, UrlFetch
from lens.application.worker import Discovery, OutboxRelay, Parser, Purger, Recheck
from lens.config import Settings

log = logging.getLogger("lens")

# Community's channel directory (AI flags) is reused for this long by the API:
# a Quick Ask then costs one Community call less. Search re-checks AI on each ask.
DIRECTORY_TTL_S = 10.0


@dataclass
class Budgets:
    ask: WorkloadBudget
    ocr: WorkloadBudget
    parse: WorkloadBudget
    sync: WorkloadBudget


@dataclass
class Container:
    settings: Settings
    redis: Redis
    store: Store
    community: GrpcCommunityAuthz
    users: GrpcUserResolver
    verifier: JWKSVerifier
    visibility: GuestVisibility
    files: MessagingFiles
    budgets: Budgets
    service: LensService
    search: SearchRetrieve
    registry: ProviderRegistry
    ask: AskService
    github: GitHubClient
    connect: GithubConnect
    fetcher: SafeFetcher
    urls: UrlBindings
    url_fetch: UrlFetch
    discovery: Discovery
    parser: Parser
    recheck: Recheck
    sync: GithubSync
    purger: Purger
    outbox: OutboxRelay
    rate: RateLimiter

    async def aclose(self) -> None:
        for close in (
            self.community.aclose,
            self.users.aclose,
            self.verifier.aclose,
            self.visibility.aclose,
            self.files.aclose,
            self.github.aclose,
            self.fetcher.aclose,
            self.search.aclose,
            self.registry.aclose,
        ):
            try:
                await close()
            except Exception:
                log.warning("close failed", exc_info=True)
        await self.store.pool.close()
        await self.redis.aclose()


def budgets_for(redis: Redis, s: Settings) -> Budgets:
    b = s.budgets
    return Budgets(
        ask=WorkloadBudget(redis, WorkloadLimit("lens.ask", b.ask_tokens_month, "month")),
        ocr=WorkloadBudget(redis, WorkloadLimit("lens.ocr", b.ocr_pages_day, "day")),
        parse=WorkloadBudget(redis, WorkloadLimit("lens.parse", b.parse_files_day, "day")),
        sync=WorkloadBudget(redis, WorkloadLimit("lens.sync", b.sync_requests_hour, "hour")),
    )


async def build(settings: Settings, *, pool_size: int = 8) -> Container:
    redis = Redis.from_url(settings.redis_url, decode_responses=True, socket_timeout=5.0)
    store = Store(await create_pool(settings.database_url, max_size=pool_size))
    community = GrpcCommunityAuthz(settings.community_grpc_addr, settings.community_internal_key)
    visibility = GuestVisibility(settings.community_url, settings.community_internal_key)
    files = MessagingFiles(settings.messaging_url, settings.messaging_lens_key)
    budgets = budgets_for(redis, settings)
    service = LensService(
        store=store,
        community=community,
        visibility=visibility,
        ask_budget=budgets.ask,
        ask_cap=settings.budgets.ask_tokens_month,
        directory_ttl_s=DIRECTORY_TTL_S,
    )
    g = settings.github
    github = GitHubClient(
        GitHubConfig(
            app_id=g.app_id,
            client_id=g.client_id,
            client_secret=g.client_secret,
            key_file=g.key_file,
            app_slug=g.app_slug,
            redirect_uri=g.redirect_uri,
            api_url=g.api_url,
            web_url=g.web_url,
        )
    )
    fetcher = SafeFetcher()
    search = SearchRetrieve(settings.search_url, settings.search_internal_key)
    registry = ProviderRegistry(RegistryConfig.load(settings.ai_profiles_path))
    events = SnsPublisher(
        endpoint=settings.sns_endpoint,
        region=settings.sns_region,
        topic_arn=settings.sns_topic_arn,
        access_key_id=settings.sns_access_key_id,
        secret=settings.sns_secret_access_key,
    )
    return Container(
        settings=settings,
        redis=redis,
        store=store,
        community=community,
        users=GrpcUserResolver(settings.identity_grpc_addr, settings.identity_internal_key),
        verifier=JWKSVerifier(settings.auth_issuer, settings.auth_client_id, settings.jwks_url),
        visibility=visibility,
        files=files,
        budgets=budgets,
        service=service,
        search=search,
        registry=registry,
        ask=AskService(service=service, store=store, search=search, registry=registry, budget=budgets.ask),
        github=github,
        connect=GithubConnect(service=service, github=github, kv=redis, enabled=g.oauth_ready),
        fetcher=fetcher,
        urls=UrlBindings(service=service, fetcher=fetcher),
        url_fetch=UrlFetch(
            store=store, fetcher=fetcher, parse_budget=budgets.parse, timeout_s=float(settings.parse_timeout_s)
        ),
        discovery=Discovery(
            store=store,
            community=community,
            visibility=visibility,
            files=files,
            every_s=settings.discovery_reconcile_s,
        ),
        parser=Parser(
            store=store,
            files=files,
            parse_budget=budgets.parse,
            ocr_budget=budgets.ocr,
            timeout_s=float(settings.parse_timeout_s),
        ),
        recheck=Recheck(store=store, files=files),
        sync=GithubSync(store=store, github=github, budget=budgets.sync, every_s=g.poll_s, visibility=visibility),
        purger=Purger(store=store),
        outbox=OutboxRelay(store=store, events=events),
        rate=RateLimiter(redis, "lens:rl"),
    )
