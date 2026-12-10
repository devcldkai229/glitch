"""Chunking, sensitivity and model routing (GL-ADR-066 Q4)."""

from __future__ import annotations

from lens.domain.model import CHUNK_MAX_BYTES, Segment, chunk, model_scope, sensitivity_for_attachment


def test_chunks_never_cross_an_anchor_and_keep_order() -> None:
    segs = [Segment("p.1", "alpha\n\nbeta"), Segment("p.2", "gamma " * 400)]
    out = chunk(segs, target=200)
    assert out[0].anchor == "p.1"
    assert out[0].text == "alpha\n\nbeta"
    assert {c.anchor for c in out[1:]} == {"p.2"}
    assert [c.ordinal for c in out] == list(range(len(out)))


def test_chunk_respects_the_byte_limit_with_multibyte_text() -> None:
    text = "đường " * 2000  # 2-3 bytes per char
    out = chunk([Segment("L1-L1", text)], target=5000)
    assert out
    assert all(len(c.text.encode()) <= CHUNK_MAX_BYTES for c in out)


def test_empty_segments_make_no_chunks() -> None:
    assert chunk([Segment("p.1", "   \n\n  ")]) == []


def test_sensitivity_and_model_scope() -> None:
    assert sensitivity_for_attachment(True) == "PUBLIC"
    assert sensitivity_for_attachment(False) == "PRIVATE"
    assert model_scope(["PUBLIC", "PUBLIC"], cloud_for_private=False) == "cloud"
    assert model_scope(["PUBLIC", "PRIVATE"], cloud_for_private=False) == "local"
    assert model_scope(["PRIVATE"], cloud_for_private=True) == "cloud_private"
