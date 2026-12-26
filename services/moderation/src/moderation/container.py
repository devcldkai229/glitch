"""Dependency wiring (the Python counterpart of cmd/api/main.go)."""

from __future__ import annotations

import logging
from dataclasses import dataclass

from redis.asyncio import Redis

from glitch_ai.auth.verifier import JWKSVerifier
from glitch_ai.clients.community import GrpcCommunityAuthz
from glitch_ai.clients.identity import GrpcUserResolver
from glitch_ai.guard.ratelimit import RateLimiter
from glitch_ai.providers.registry import ProviderRegistry, RegistryConfig
from moderation.adapters.outbound.clients import MessagingModeration, RedisFlood
from moderation.adapters.postgres.store import Store, create_pool
from moderation.application.cascade import Cascade
from moderation.application.judge import ModelJudge
from moderation.application.service import Service
from moderation.application.worker import Worker
from moderation.config import Settings
from moderation.domain.classifier import Classifier

log = logging.getLogger("moderation")

EMBED_PROFILE = "messages"


@dataclass
class Container:
    settings: Settings
    redis: Redis
    store: Store
    registry: ProviderRegistry
    community: GrpcCommunityAuthz
    users: GrpcUserResolver
    verifier: JWKSVerifier
    messaging: MessagingModeration
    service: Service
    worker: Worker
    rate: RateLimiter

    async def aclose(self) -> None:
        for close in (
            self.registry.aclose,
            self.community.aclose,
            self.users.aclose,
            self.verifier.aclose,
            self.messaging.aclose,
        ):
            try:
                await close()
            except Exception:
                log.warning("close failed", exc_info=True)
        await self.store.pool.close()
        await self.redis.aclose()


def build_cascade(registry: ProviderRegistry) -> Cascade:
    classifier = Classifier.load()
    profile = registry.config.embeddings[EMBED_PROFILE]
    if profile.model != classifier.embedding or profile.dimensions != classifier.dimensions:
        raise RuntimeError("the classifier was trained for another embedding model; retrain it first")
    return Cascade(classifier, registry.embedder(EMBED_PROFILE), ModelJudge(registry))


async def build(settings: Settings, *, pool_size: int = 8) -> Container:
    redis = Redis.from_url(settings.redis_url, decode_responses=True, socket_timeout=5.0)
    store = Store(await create_pool(settings.database_url, max_size=pool_size))
    registry = ProviderRegistry(RegistryConfig.load(settings.ai_profiles_path))
    community = GrpcCommunityAuthz(settings.community_grpc_addr, settings.community_internal_key)
    messaging = MessagingModeration(settings.messaging_url, settings.messaging_moderation_key)
    cascade = build_cascade(registry)
    return Container(
        settings=settings,
        redis=redis,
        store=store,
        registry=registry,
        community=community,
        users=GrpcUserResolver(settings.identity_grpc_addr, settings.identity_internal_key),
        verifier=JWKSVerifier(settings.auth_issuer, settings.auth_client_id, settings.jwks_url),
        messaging=messaging,
        service=Service(store=store, community=community, cascade=cascade, ai_enabled=settings.ai_enabled),
        worker=Worker(
            store=store,
            cascade=cascade,
            community=community,
            messaging=messaging,
            flood=RedisFlood(redis),
            enabled=settings.enabled,
            ai_enabled=settings.ai_enabled,
        ),
        rate=RateLimiter(redis, "moderation:rl"),
    )
