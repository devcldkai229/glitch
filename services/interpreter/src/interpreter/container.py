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
from interpreter.adapters.outbound.clients import MediaInternal, MessagingOnBehalf, ProfileOnBehalf
from interpreter.adapters.postgres.store import SessionStore, create_pool
from interpreter.adapters.speech.bus import CaptionBus
from interpreter.application.sessions import Sessions
from interpreter.application.translate_message import TranslateMessage
from interpreter.application.translator import Translator
from interpreter.config import Settings

log = logging.getLogger("interpreter")


@dataclass
class Container:
    settings: Settings
    redis: Redis
    store: SessionStore
    registry: ProviderRegistry
    community: GrpcCommunityAuthz
    users: GrpcUserResolver
    verifier: JWKSVerifier
    messages: MessagingOnBehalf
    profiles: ProfileOnBehalf
    media: MediaInternal
    bus: CaptionBus
    translator: Translator
    translate: TranslateMessage
    sessions: Sessions
    rate: RateLimiter

    async def aclose(self) -> None:
        for close in (
            self.registry.aclose,
            self.community.aclose,
            self.users.aclose,
            self.verifier.aclose,
            self.messages.aclose,
            self.profiles.aclose,
            self.media.aclose,
        ):
            try:
                await close()
            except Exception:
                log.warning("close failed", exc_info=True)
        await self.store.pool.close()
        await self.redis.aclose()


async def build(settings: Settings, *, pool_size: int = 8) -> Container:
    redis = Redis.from_url(settings.redis_url, decode_responses=True, socket_timeout=5.0)
    store = SessionStore(await create_pool(settings.database_url, max_size=pool_size))
    registry = ProviderRegistry(RegistryConfig.load(settings.ai_profiles_path))
    community = GrpcCommunityAuthz(settings.community_grpc_addr, settings.community_internal_key)
    media = MediaInternal(settings.media_url, settings.media_internal_key)
    translator = Translator(registry)
    messages = MessagingOnBehalf(settings.messaging_url)
    profiles = ProfileOnBehalf(settings.identity_url)
    return Container(
        settings=settings,
        redis=redis,
        store=store,
        registry=registry,
        community=community,
        users=GrpcUserResolver(settings.identity_grpc_addr, settings.identity_internal_key),
        verifier=JWKSVerifier(settings.cognito_issuer, settings.cognito_client_id, settings.jwks_url),
        messages=messages,
        profiles=profiles,
        media=media,
        bus=CaptionBus(redis),
        translator=translator,
        translate=TranslateMessage(
            messages=messages, profiles=profiles, community=community, translator=translator, redis=redis
        ),
        sessions=Sessions(store=store, media=media, community=community),
        rate=RateLimiter(redis, "interp:rl"),
    )
