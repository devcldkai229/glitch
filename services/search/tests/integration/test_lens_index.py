"""glitch-lens-chunks against real Elasticsearch: scope filters, sensitivity,
supersede and purge (AI-9 B3)."""

from __future__ import annotations

from elasticsearch import AsyncElasticsearch

from search.adapters.es.index import EsIndex
from search.adapters.es.lens import LENS_ALIAS, LENS_INDEX, LensChunkDoc, LensIndex, lens_body

from .conftest import refresh

C = "00000000-0000-7000-8000-00000000c001"
CH, OTHER = "00000000-0000-7000-8000-0000000000c1", "00000000-0000-7000-8000-0000000000c2"
S1, S2 = "00000000-0000-7000-8000-0000000000a1", "00000000-0000-7000-8000-0000000000a2"


def _doc(aid: str, n: int, src: str, ch: str, sens: str, text: str) -> LensChunkDoc:
    return LensChunkDoc(aid, 1, n, src, "ATTACHMENT", C, ch, sens, f"p.{n + 1}", "", None, "spec.pdf", text)


async def test_lens_index_scope_sensitivity_and_purge(index: EsIndex, es: AsyncElasticsearch) -> None:
    icu = await index.has_icu()
    assert await index.ensure_index(LENS_INDEX, LENS_ALIAS, lens_body(1, icu))
    lens = LensIndex(es)
    await lens.upsert(
        [
            _doc("a1", 0, S1, CH, "PRIVATE", "webhook retry with exponential backoff"),
            _doc("a2", 0, S2, CH, "PUBLIC", "webhook signature uses HMAC"),
            _doc("a3", 0, S1, OTHER, "PUBLIC", "webhook in another channel"),
        ]
    )
    await refresh(es)

    def ids(hits: list) -> set[str]:
        return {h.artifact_id for h in hits}

    both = await lens.search(
        "webhook", community_id=C, channel_id=CH, source_ids=[S1, S2], sensitivities=["PUBLIC", "PRIVATE"], size=10
    )
    assert ids(both) == {"a1", "a2"}  # never the other channel
    public = await lens.search(
        "webhook", community_id=C, channel_id=CH, source_ids=[S1, S2], sensitivities=["PUBLIC"], size=10
    )
    assert ids(public) == {"a2"}
    only_s2 = await lens.search(
        "webhook", community_id=C, channel_id=CH, source_ids=[S2], sensitivities=["PUBLIC", "PRIVATE"], size=10
    )
    assert ids(only_s2) == {"a2"}  # a source Lens no longer serves is filtered out
    channel_wide = await lens.search(
        "webhook",
        community_id=C,
        channel_id=CH,
        source_ids=None,
        excluded_source_ids=[S1],
        sensitivities=["PUBLIC", "PRIVATE"],
        size=10,
    )
    assert ids(channel_wide) == {"a2"}  # S2: no whitelist, the excluded source is skipped
    hit = next(h for h in both if h.artifact_id == "a1")
    assert (hit.anchor, hit.sensitivity) == ("p.1", "PRIVATE")

    await lens.delete_by(C, "source_id", [S1])
    await refresh(es)
    left = await lens.search(
        "webhook", community_id=C, channel_id=OTHER, source_ids=[S1], sensitivities=["PUBLIC"], size=10
    )
    assert left == []  # purge removes the source in every channel
    await lens.delete_by(C, "channel_id", [CH])
    await refresh(es)
    assert (
        await lens.search(
            "webhook", community_id=C, channel_id=CH, source_ids=[S1, S2], sensitivities=["PUBLIC", "PRIVATE"], size=10
        )
        == []
    )
