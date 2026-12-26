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
from glitch_ai.guard.budget import BudgetGuard
from glitch_ai.guard.ratelimit import RateLimiter
from glitch_ai.providers.registry import ProviderRegistry, RegistryConfig, ResilientEmbedding
from search.adapters.es.index import CHUNKS_ALIAS, EsIndex, chunks_index_name
from search.adapters.es.lens import LensIndex, lens_vector_field
from search.adapters.outbound.lens import HttpLensChunks
from search.adapters.postgres.store import SearchStore, create_pool
from search.application.acl import Acl
from search.application.ask import AskService
from search.application.chunker import Chunker
from search.application.indexer import Indexer
from search.application.lens_indexer import LensIndexer
from search.application.lens_retrieval import LensRetriever
from search.application.retrieval import Retriever
from search.application.search_messages import SearchMessages
from search.config import Settings

log = logging.getLogger("search")

EMBEDDING_PROFILE = "messages"


@dataclass
class Container:
    settings: Settings
    redis: Redis
    es: AsyncElasticsearch
    store: SearchStore
    index: EsIndex
    registry: ProviderRegistry
    embedder: ResilientEmbedding | None
    chunks_index: str
    community: GrpcCommunityAuthz
    users: GrpcUserResolver
    messages: HttpMessageReader
    verifier: JWKSVerifier
    acl: Acl
    retriever: Retriever
    search: SearchMessages
    ask: AskService
    rate: RateLimiter
    lens_index: LensIndex
    lens_retriever: LensRetriever

    def lens_indexer(self, *, vectors: bool = True) -> tuple[LensIndexer, HttpLensChunks]:
        """`vectors=False` indexes BM25 only (the vector field could not be ensured)."""
        client = HttpLensChunks(self.settings.lens_url, self.settings.lens_internal_key)
        return LensIndexer(self.lens_index, client, self.embedder if vectors else None), client

    def indexer(self) -> Indexer:
        return Indexer(self.store, self.index, self.community)

    def chunker(self) -> Chunker:
        return Chunker(
            store=self.store,
            index=self.index,
            messages=self.messages,
            community=self.community,
            embedder=self.embedder,
            index_name=self.chunks_index,
            debounce_s=self.settings.chunk_debounce_s,
        )

    async def aclose(self) -> None:
        for close in (
            self.registry.aclose,
            self.community.aclose,
            self.users.aclose,
            self.messages.aclose,
            self.verifier.aclose,
            self.es.close,
        ):
            try:
                await close()
            except Exception:
                log.warning("close failed", exc_info=True)
        await self.store.pool.close()
        await self.redis.aclose()


async def build(settings: Settings, *, pool_size: int = 10) -> Container:
    redis = Redis.from_url(settings.redis_url, decode_responses=True, socket_timeout=2.0)
    es = AsyncElasticsearch(
        settings.es_url,
        basic_auth=(settings.es_username, settings.es_password),
        request_timeout=10,
        max_retries=2,
        retry_on_timeout=True,
    )
    pool = await create_pool(settings.database_url, max_size=pool_size)
    store = SearchStore(pool)
    registry = ProviderRegistry(RegistryConfig.load(settings.ai_profiles_path))
    embedder = registry.embedder(EMBEDDING_PROFILE) if EMBEDDING_PROFILE in registry.config.embeddings else None

    active = await store.active_index(CHUNKS_ALIAS)
    if active is not None:
        chunks_index = active[0]
        if embedder is not None and (
            active[1] != f"{embedder.provider}:{embedder.model_id}" or active[2] != embedder.dimensions
        ):
            raise RuntimeError("configured embedding model differs from the ACTIVE chunk index; reindex first")
    elif embedder is not None:
        chunks_index = chunks_index_name(embedder.model_id, embedder.dimensions)
    else:
        chunks_index = CHUNKS_ALIAS

    index = EsIndex(es)
    community = GrpcCommunityAuthz(settings.community_grpc_addr, settings.community_internal_key)
    users = GrpcUserResolver(settings.identity_grpc_addr, settings.identity_internal_key)
    messages = HttpMessageReader(settings.messaging_url, settings.messaging_internal_key)
    verifier = JWKSVerifier(settings.auth_issuer, settings.auth_client_id, settings.jwks_url)
    acl = Acl(community, redis)
    retriever = Retriever(index, acl, messages, redis, embedder)
    # GL-ADR-067: Lens chunks carry the same model's vector in a model-named field.
    lens_index = (
        LensIndex(es, vector_field=lens_vector_field(embedder.model_id, embedder.dimensions), dims=embedder.dimensions)
        if embedder is not None and settings.lens_hybrid
        else LensIndex(es)
    )
    ask = AskService(
        acl=acl,
        retriever=retriever,
        registry=registry,
        store=store,
        redis=redis,
        budget=BudgetGuard(redis, settings.ai_monthly_token_cap),
        timezone=settings.timezone,
    )
    return Container(
        settings=settings,
        redis=redis,
        es=es,
        store=store,
        index=index,
        registry=registry,
        embedder=embedder,
        chunks_index=chunks_index,
        community=community,
        users=users,
        messages=messages,
        verifier=verifier,
        acl=acl,
        retriever=retriever,
        search=SearchMessages(index, acl, messages),
        ask=ask,
        rate=RateLimiter(redis, "search:rl"),
        lens_index=lens_index,
        lens_retriever=LensRetriever(lens_index, retriever.embed_query if lens_index.vector_field else None),
    )
