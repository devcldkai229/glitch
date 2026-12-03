"""Dependency wiring (the Python counterpart of cmd/api/main.go)."""

from __future__ import annotations

import logging
from dataclasses import dataclass
from pathlib import Path

from redis.asyncio import Redis

from glitch_ai.auth.verifier import JWKSVerifier
from glitch_ai.clients.community import GrpcCommunityAuthz
from glitch_ai.clients.identity import GrpcUserResolver
from glitch_ai.clients.media import MediaInternal
from glitch_ai.guard.ratelimit import RateLimiter
from glitch_ai.providers.registry import ProviderRegistry, RegistryConfig
from glitch_ai.speech.tts import PiperSynthesizer, SpeechSynthesizer
from voice_memory.adapters.outbound.clients import IdentityNames, SearchRetrieve, SnsPublisher
from voice_memory.adapters.postgres.store import Store, create_pool
from voice_memory.application.analysis import Analyzer
from voice_memory.application.ask import Asker
from voice_memory.application.notes import Notes
from voice_memory.application.sessions import Sessions
from voice_memory.config import Settings

log = logging.getLogger("voice_memory")


@dataclass
class Container:
    settings: Settings
    redis: Redis
    store: Store
    registry: ProviderRegistry
    community: GrpcCommunityAuthz
    users: GrpcUserResolver
    verifier: JWKSVerifier
    media: MediaInternal
    names: IdentityNames
    search: SearchRetrieve
    sns: SnsPublisher
    sessions: Sessions
    analyzer: Analyzer
    asker: Asker
    notes: Notes
    rate: RateLimiter
    tts: SpeechSynthesizer | None = None

    async def aclose(self) -> None:
        for close in (
            self.registry.aclose,
            self.community.aclose,
            self.users.aclose,
            self.verifier.aclose,
            self.media.aclose,
            self.names.aclose,
            self.search.aclose,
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
    community = GrpcCommunityAuthz(settings.community_grpc_addr, settings.community_internal_key)
    media = MediaInternal(settings.media_url, settings.media_internal_key)
    names = IdentityNames(settings.identity_url, settings.identity_internal_key)
    search = SearchRetrieve(settings.search_url, settings.search_internal_key)
    asker = Asker(registry=registry, store=store, names=names, search=search)
    sessions = Sessions(store=store, media=media, community=community, capture_enabled=settings.capture_enabled)
    return Container(
        settings=settings,
        redis=redis,
        store=store,
        registry=registry,
        community=community,
        users=GrpcUserResolver(settings.identity_grpc_addr, settings.identity_internal_key),
        verifier=JWKSVerifier(settings.cognito_issuer, settings.cognito_client_id, settings.jwks_url),
        media=media,
        names=names,
        search=search,
        sns=SnsPublisher(
            endpoint=settings.sns_endpoint,
            region=settings.sns_region,
            topic_arn=settings.sns_topic_arn,
            access_key_id=settings.sns_access_key_id,
            secret=settings.sns_secret_access_key,
        ),
        sessions=sessions,
        analyzer=Analyzer(registry, store),
        asker=asker,
        notes=Notes(store=store, asker=asker, access=sessions.access),
        rate=RateLimiter(redis, "vm:rl"),
        tts=PiperSynthesizer(Path(settings.tts_voices_dir), dict(settings.tts_voices))
        if settings.tts_enabled
        else None,
    )
