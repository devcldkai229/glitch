"""Dependency wiring (the Python counterpart of cmd/api/main.go)."""

from __future__ import annotations

import logging
from dataclasses import dataclass

from redis.asyncio import Redis

from catchup.adapters.outbound.clients import ReadStates, SnsPublisher
from catchup.adapters.postgres.store import Store, create_pool
from catchup.application.llm import RegistryLlm
from catchup.application.service import CatchupService
from catchup.application.summarizer import Summarizer
from catchup.application.worker import Daily, OutboxRelay, Warmer
from catchup.config import Settings
from glitch_ai.auth.verifier import JWKSVerifier
from glitch_ai.clients.community import GrpcCommunityAuthz
from glitch_ai.clients.identity import GrpcUserResolver
from glitch_ai.clients.messaging import HttpMessageReader
from glitch_ai.guard.ratelimit import RateLimiter
from glitch_ai.providers.registry import ProviderRegistry, RegistryConfig

log = logging.getLogger("catchup")


@dataclass
class Container:
    settings: Settings
    redis: Redis
    store: Store
    registry: ProviderRegistry
    community: GrpcCommunityAuthz
    users: GrpcUserResolver
    verifier: JWKSVerifier
    messages: HttpMessageReader
    cursors: ReadStates
    service: CatchupService
    warmer: Warmer
    daily: Daily
    outbox: OutboxRelay
    rate: RateLimiter

    async def aclose(self) -> None:
        for close in (
            self.registry.aclose,
            self.community.aclose,
            self.users.aclose,
            self.verifier.aclose,
            self.messages.aclose,
            self.cursors.aclose,
        ):
            try:
                await close()
            except Exception:
                log.warning("close failed", exc_info=True)
        await self.store.pool.close()
        await self.redis.aclose()


async def build(settings: Settings, *, pool_size: int = 8) -> Container:
    redis = Redis.from_url(settings.redis_url, decode_responses=True, socket_timeout=5.0)
    store = Store(await create_pool(settings.database_url, max_size=pool_size))
    registry = ProviderRegistry(RegistryConfig.load(settings.ai_profiles_path))
    llm = RegistryLlm(registry)
    community = GrpcCommunityAuthz(settings.community_grpc_addr, settings.community_internal_key)
    messages = HttpMessageReader(settings.messaging_url, settings.messaging_internal_key)
    cursors = ReadStates(settings.messaging_url, settings.messaging_internal_key)
    summarizer = Summarizer(store=store, messages=messages, llm=llm, language=settings.segment_language)
    service = CatchupService(
        store=store, community=community, messages=messages, cursors=cursors, llm=llm, summarizer=summarizer
    )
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
        registry=registry,
        community=community,
        users=GrpcUserResolver(settings.identity_grpc_addr, settings.identity_internal_key),
        verifier=JWKSVerifier(settings.auth_issuer, settings.auth_client_id, settings.jwks_url),
        messages=messages,
        cursors=cursors,
        service=service,
        warmer=Warmer(store=store, community=community, messages=messages, summarizer=summarizer),
        daily=Daily(store=store, service=service),
        outbox=OutboxRelay(store=store, events=events),
        rate=RateLimiter(redis, "catchup:rl"),
    )
