"""The chunker drains a full queue without sleeping between passes."""

import asyncio

from search.application.chunker import CLAIM_BATCH, Chunker, ChunkStats


async def test_full_claims_run_back_to_back_and_a_short_one_waits() -> None:
    chunker = Chunker.__new__(Chunker)
    stop = asyncio.Event()
    passes = [CLAIM_BATCH, CLAIM_BATCH, 3]
    seen: list[int] = []

    async def run_once() -> ChunkStats:
        seen.append(passes[len(seen)])
        if len(seen) == len(passes):
            stop.set()
        return ChunkStats(channels=seen[-1])

    chunker.run_once = run_once  # type: ignore[method-assign, assignment]
    # A poll of an hour: the test only ends in time if full passes do not sleep.
    await asyncio.wait_for(chunker.run_forever(3600, stop), timeout=5)
    assert seen == passes
