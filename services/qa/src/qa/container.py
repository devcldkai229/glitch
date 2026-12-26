"""Dependency wiring (the Python counterpart of cmd/api/main.go)."""

from __future__ import annotations

import logging
from dataclasses import dataclass

from elasticsearch import AsyncElasticsearch
from redis.asyncio import Redis

from glitch_ai.auth.verifier import JWKSVerifier
from glitch_ai.clients.community import GrpcCommunityAuthz
from glitch_ai.clients.identity import GrpcUserResolver
from glitch_ai.clients.messaging import HttpMessageReader
from glitch_ai.guard.ratelimit import RateLimiter
from glitch_ai.providers.registry import ProviderRegistry, RegistryConfig
from qa.adapters.es.cards import CardIndex
from qa.adapters.outbound.clients import BotMessages, RealtimePublisher, SearchRetrieve
from qa.adapters.postgres.store import Store, create_pool
from qa.application.answerer import Answerer
from qa.application.curator import Curator
from qa.application.detector import Detector
from qa.application.llm import RegistryLlm
from qa.application.service import QaService
from qa.config import Settings

log = logging.getLogger("qa")


@dataclass
class Container:
    settings: Settings
    redis: Redis
    store: Store
    registry: ProviderRegistry
    llm: RegistryLlm
    community: GrpcCommunityAuthz
    users: GrpcUserResolver
    verifier: JWKSVerifier
    messages: HttpMessageReader
    search: SearchRetrieve
    bot: BotMessages
    es: AsyncElasticsearch
    card_index: CardIndex
    realtime: RealtimePublisher
    service: QaService
    detector: Detector
    answerer: Answerer
    curator: Curator
    rate: RateLimiter

    async def aclose(self) -> None:
        for close in (
            self.registry.aclose,
            self.community.aclose,
            self.users.aclose,
            self.verifier.aclose,
            self.messages.aclose,
            self.search.aclose,
            self.bot.aclose,
            self.es.close,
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
    search = SearchRetrieve(settings.search_url, settings.search_internal_key)
    bot = BotMessages(settings.messaging_url, settings.messaging_bot_key)
    es = AsyncElasticsearch(
        settings.es_url,
        basic_auth=(settings.es_username, settings.es_password) if settings.es_password else None,
        request_timeout=10,
        max_retries=2,
        retry_on_timeout=True,
    )
    card_index = CardIndex(es)
    realtime = RealtimePublisher(redis)
    service = QaService(
        store=store, community=community, messages=messages, bot=bot, realtime=realtime, cards=card_index, llm=llm
    )
    return Container(
        settings=settings,
        redis=redis,
        store=store,
        registry=registry,
        llm=llm,
        community=community,
        users=GrpcUserResolver(settings.identity_grpc_addr, settings.identity_internal_key),
        verifier=JWKSVerifier(settings.auth_issuer, settings.auth_client_id, settings.jwks_url),
        messages=messages,
        search=search,
        bot=bot,
        es=es,
        card_index=card_index,
        realtime=realtime,
        service=service,
        detector=Detector(store=store, messages=messages, community=community, llm=llm),
        answerer=Answerer(
            store=store,
            messages=messages,
            community=community,
            retriever=search,
            cards=card_index,
            llm=llm,
            bot=bot,
            realtime=realtime,
        ),
        curator=Curator(store=store, messages=messages, cards=card_index, llm=llm),
        rate=RateLimiter(redis, "qa:rl"),
    )
