"""Safety Cascade: which stage decides, and what happens when a stage is down."""

from __future__ import annotations

import pytest

from moderation.application.cascade import FLOOD_REPEATS, Cascade, Item
from moderation.domain.classifier import Classifier
from moderation.domain.policy import Settings
from tests.unit.fakes import LABELS, FakeEmbedder, FakeJudge, ScriptedClassifier

HIDE = Settings("c", mode="AUTO_HIDE", blocked_words=("cấm",))
FLAG = Settings("c", mode="FLAG", blocked_words=("cấm",))


def cascade(judge: FakeJudge | None = None, **bad: float) -> tuple[Cascade, FakeEmbedder]:
    e = FakeEmbedder()
    return Cascade(ScriptedClassifier(**bad), e, judge), e


async def one(c: Cascade, s: Settings, text: str = "một câu bất kỳ", *, ai: bool = True, repeats: int = 1):  # type: ignore[no-untyped-def]
    return (await c.run([Item(text, s, ai, repeats)]))[0]


async def test_the_communitys_word_list_hides_without_ai() -> None:
    c, e = cascade()
    f = await one(c, HIDE, "từ cấm đây")
    assert f and (f.stage, f.action, f.category) == ("RULE", "HIDE", "blocked_word")
    f = await one(c, FLAG, "từ cấm đây")
    assert f and f.action == "FLAG"
    assert e.calls == []


async def test_hiding_takes_two_models_that_agree() -> None:
    judge = FakeJudge("threat")
    c, _ = cascade(judge, threat=0.97)
    f = await one(c, HIDE)
    assert f and (f.stage, f.category, f.action) == ("CLASSIFIER", "threat", "HIDE")
    for answer in (None, TimeoutError()):  # it disagrees, or it does not answer
        judge.answer = answer
        f = await one(c, HIDE)
        assert f and (f.category, f.action) == ("threat", "FLAG")
    c, _ = cascade(None, threat=0.97)
    f = await one(c, HIDE)
    assert f and f.action == "FLAG"


async def test_flag_mode_needs_no_second_opinion_when_sure() -> None:
    judge = FakeJudge("threat")
    c, _ = cascade(judge, threat=0.97)
    f = await one(c, FLAG)
    assert f and f.action == "FLAG" and judge.asked == []


async def test_doubt_goes_to_the_judge_and_never_hides() -> None:
    judge = FakeJudge("insult")
    c, _ = cascade(judge, insult=0.7)
    f = await one(c, HIDE)
    assert f and (f.stage, f.category, f.action) == ("MODEL", "insult", "FLAG")
    judge.answer = None
    assert await one(c, HIDE) is None
    assert len(judge.asked) == 2


async def test_clear_text_does_not_reach_the_judge() -> None:
    judge = FakeJudge("insult")
    c, _ = cascade(judge, insult=0.2)
    assert await one(c, HIDE) is None and judge.asked == []


async def test_only_the_categories_the_community_chose() -> None:
    judge = FakeJudge("insult")
    c, _ = cascade(judge, insult=0.97)
    only_spam = Settings("c", mode="AUTO_HIDE", categories=("spam",))
    assert await one(c, only_spam) is None
    c, _ = cascade(judge, insult=0.3, spam=0.4)
    assert await one(c, only_spam) is None  # the judge called it an insult, which was not asked for


async def test_no_ai_without_consent() -> None:
    c, e = cascade(FakeJudge("threat"), threat=0.99)
    assert await one(c, HIDE, ai=False) is None and e.calls == []


async def test_fails_open_when_the_models_are_down() -> None:
    c, e = cascade(FakeJudge(TimeoutError()), threat=0.99)
    e.fail = True
    assert await one(c, HIDE) is None
    f = await one(c, HIDE, "từ cấm đây")
    assert f and f.action == "HIDE"  # the rules do not need a model


@pytest.mark.parametrize(("score", "flagged"), [(0.7, False), (0.85, True)])
async def test_without_a_judge_only_a_rather_sure_classifier_counts(score: float, flagged: bool) -> None:
    for judge in (None, FakeJudge(TimeoutError())):
        c, _ = cascade(judge, spam=score)
        f = await one(c, HIDE)
        assert (f is not None) is flagged
        assert f is None or f.action == "FLAG"


async def test_flood_is_flagged_but_small_talk_is_not() -> None:
    c, _ = cascade()
    f = await one(c, HIDE, "vào nhóm này nhận quà nhé", repeats=FLOOD_REPEATS)
    assert f and (f.model, f.action) == ("repeat_flood", "FLAG")
    assert await one(c, HIDE, "haha", repeats=50) is None


async def test_a_suspicion_can_become_certain() -> None:
    c, _ = cascade(FakeJudge("spam"), spam=0.98)
    f = await one(c, HIDE, "https://dlscord.com/nitro")
    assert f and (f.stage, f.action) == ("CLASSIFIER", "HIDE")
    c, _ = cascade(FakeJudge(None), spam=0.6)
    f = await one(c, HIDE, "https://dlscord.com/nitro")
    assert f and (f.stage, f.category, f.action) == ("RULE", "scam_link", "FLAG")


def test_shipped_classifier() -> None:
    c = Classifier.load()
    assert c.labels == LABELS and c.dimensions == 1024 and c.embedding == "ollama:bge-m3"
    v = c.predict([0.01 * ((n * 7919) % 101 - 50) for n in range(1024)])
    assert abs(sum(v.probs.values()) - 1.0) < 1e-9
    with pytest.raises(ValueError, match="dimensions"):
        c.predict([1.0] * 8)


def test_softmax_by_hand() -> None:
    c = Classifier("t", "m", ("ok", "spam"), [[1.0, 0.0, 0.0], [0.0, 1.0, 0.5]])
    v = c.predict([0.0, 2.0])  # normalised to (0, 1): logits 0 and 1.5
    assert v.probs["spam"] == pytest.approx(0.8175744761936437)
