from __future__ import annotations

import string

from qa.domain.answer import (
    PUBLIC_REPLY,
    SUGGEST,
    card_strength,
    check_citations,
    contains_secret,
    evidence_scope,
    fused_confidence,
    normalize_tags,
    public_safe,
    retrieval_strength,
    strip_refs,
)
from qa.domain.detect import ASSISTANT_USER_ID, detect, heuristic_score
from tests.unit.fakes import msg, uid


def test_heuristic_scores_questions_high_and_chatter_low() -> None:
    assert heuristic_score("Cài Docker bị lỗi port 5432 thì sửa sao?") >= 0.6
    assert heuristic_score("How do I reset my password?") >= 0.6
    assert heuristic_score("ok") == 0.0
    assert heuristic_score("hôm nay trời đẹp quá mọi người ơi") < 0.3


def test_detect_skips_bots_replies_and_hidden() -> None:
    ch = uid()
    assert detect(msg(ch, 1, "Làm sao để bật voice?", kind="BOT")).verdict == "skip"
    assert detect(msg(ch, 1, "Làm sao để bật voice?", author=ASSISTANT_USER_ID)).verdict == "skip"
    assert detect(msg(ch, 1, "Làm sao để bật voice?", reply_to=uid())).reason == "conversation"
    assert detect(msg(ch, 1, "Làm sao để bật voice?", thread_root=uid())).reason == "conversation"
    assert detect(msg(ch, 1, None, deleted=True)).reason == "not_visible"
    assert detect(msg(ch, 1, "Làm sao để bật voice?")).verdict == "question"


def test_detect_grey_zone_is_ambiguous() -> None:
    d = detect(msg(uid(), 1, "mình bị mất kết nối liên tục từ tối qua"))
    assert d.verdict == "ambiguous"


def test_citations_keep_only_given_refs() -> None:
    c = check_citations("Đổi port [E2] hoặc tắt service [K1][E9].", ["E1", "E2", "K1"])
    assert c is not None
    assert c.cited == ("E2", "K1")
    assert "[E9]" not in c.text
    assert check_citations("Không có nguồn [E7].", ["E1"]) is None
    assert check_citations("Không trích dẫn gì cả.", ["E1"]) is None


def test_strip_refs_for_public_body() -> None:
    assert strip_refs("Đổi port [E2] , hoặc tắt [K1][E3].") == "Đổi port, hoặc tắt."


def test_confidence_is_capped_by_weak_support() -> None:
    # Model says 0.9 but evidence is weak -> blocked at the default 0.7 threshold.
    weak = fused_confidence(0.9, retrieval=retrieval_strength(0.004), card=0.0)
    assert weak < 0.7
    strong = fused_confidence(0.9, retrieval=retrieval_strength(2 / 61), card=0.0)
    assert strong == 0.9
    assert fused_confidence(0.9, retrieval=0.0, card=card_strength(0.97)) == 0.9
    assert card_strength(0.7) == 0.0


def test_public_scope_is_the_question_channel_and_what_every_member_reads() -> None:
    here, private, shared, ai_off = uid(), uid(), uid(), uid()
    assert evidence_scope(PUBLIC_REPLY, here, {here, private}) == [here]
    assert set(evidence_scope(PUBLIC_REPLY, here, {here, private, shared}, {shared, ai_off})) == {here, shared}
    # SUGGEST is private to the asker: the shared list does not narrow it.
    assert set(evidence_scope(SUGGEST, here, {here, private}, {shared})) == {here, private}
    assert sorted(evidence_scope(SUGGEST, here, {here, private})) == sorted([here, private])
    # The asker cannot read the question's channel (or AI is off there): nothing.
    assert evidence_scope(SUGGEST, here, {private}) == []


def test_public_safe_needs_a_known_shared_source() -> None:
    here, shared, private = uid(), uid(), uid()
    assert public_safe(here, [here, shared], {shared})
    assert not public_safe(here, [here, private], {shared})
    assert not public_safe(here, [None], {shared})


def test_secret_patterns() -> None:
    # Credential-shaped samples are built at runtime (repo secret guard).
    fake_key_id = "AK" + "IA" + string.ascii_uppercase[:16]
    assert contains_secret(["password: hunter2hunter2"])
    assert contains_secret([f"key {fake_key_id} leaked"])
    assert contains_secret(["postgres://app:" + "s3cretpw" + "@db:5432/x"])
    assert not contains_secret(["map 5433:5432 in compose"])


def test_tags_are_normalized() -> None:
    assert normalize_tags(["Docker", "docker", " Port 5432! ", ""]) == ["docker", "port 5432"]
