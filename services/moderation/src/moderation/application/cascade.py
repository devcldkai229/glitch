"""The Safety Cascade (AI-1): rules, then the classifier, then a local model
for the doubtful cases and before anything is hidden. Each later stage is slower and rarer.

A stage that cannot answer never blocks a message and never invents a
finding: the earlier stages' result stands (FR-066).
"""

from __future__ import annotations

import logging
from collections.abc import Sequence
from dataclasses import dataclass, replace

from moderation.application.ports import Embedder, Judge
from moderation.domain import rules
from moderation.domain.classifier import Classifier, Verdict
from moderation.domain.policy import (
    ASK_AT,
    CATEGORIES,
    FLAG_WITHOUT_JUDGE_AT,
    HIDE_AT,
    Finding,
    Settings,
    action_for,
)
from moderation.domain.text import normalize
from moderation.metrics import metrics

log = logging.getLogger("moderation.cascade")

UNKNOWN = "?"  # the judging model did not answer
MAX_CHARS = 2000  # as in training
FLOOD_REPEATS = 5
FLOOD_MIN_CHARS = 12  # "ok", "haha" and "+1" are no flood


@dataclass(frozen=True)
class Item:
    text: str
    settings: Settings
    ai: bool  # the community (and channel) consented to AI features
    repeats: int = 0


class Cascade:
    def __init__(self, classifier: Classifier, embedder: Embedder | None, judge: Judge | None) -> None:
        self.classifier = classifier
        self.embedder = embedder
        self.judge = judge

    async def run(self, items: Sequence[Item]) -> list[Finding | None]:
        out: list[Finding | None] = [self._rules(i) for i in items]
        # A certain rule needs no second opinion; a mere suspicion may still be
        # raised to certainty by the classifier.
        todo = [
            n
            for n, (i, f) in enumerate(zip(items, out, strict=True))
            if i.ai and i.settings.categories and normalize(i.text) and (f is None or f.score < HIDE_AT)
        ]
        verdicts = await self._classify([items[n].text for n in todo]) if todo else {}
        for k, n in enumerate(todo):
            v = verdicts.get(k)
            if v is not None:
                out[n] = await self._weigh(items[n], v, out[n])
        return out

    def _rules(self, i: Item) -> Finding | None:
        m = rules.check(i.text, i.settings.blocked_words, i.settings.blocked_domains)
        if m is None and i.repeats >= FLOOD_REPEATS and len(normalize(i.text)) >= FLOOD_MIN_CHARS:
            m = rules.Match("repeat_flood", "spam", 0.9)
        if m is None:
            return None
        action = action_for(i.settings.mode, m.score, certain=m.certain)
        return Finding("RULE", m.category, m.score, action, model=m.rule)

    async def _classify(self, texts: list[str]) -> dict[int, Verdict]:
        if self.embedder is None:
            return {}
        try:
            vectors = await self.embedder.embed([t[:MAX_CHARS] for t in texts], "document")
        except Exception as e:
            metrics.ai_skipped.labels(stage="CLASSIFIER").inc(len(texts))
            log.warning("classifier skipped", extra={"error": type(e).__name__, "messages": len(texts)})
            return {}
        return {k: self.classifier.predict(v) for k, v in enumerate(vectors)}

    async def _weigh(self, i: Item, v: Verdict, rule: Finding | None) -> Finding | None:
        category, score = v.top(i.settings.categories)
        certain = score >= HIDE_AT
        if not certain and (rule is not None or v.bad < ASK_AT or score < ASK_AT / 2):
            return rule  # already going to people, or nothing the community asked about
        flag = Finding("CLASSIFIER", category, score, "FLAG", model=self.classifier.version)
        if certain and i.settings.mode != "AUTO_HIDE":
            return flag  # people look at it either way: no second opinion needed
        try:
            answer = await self.judge.judge(i.text[:MAX_CHARS]) if self.judge else UNKNOWN
        except Exception as e:
            metrics.ai_skipped.labels(stage="MODEL").inc()
            log.warning("judge skipped", extra={"error": type(e).__name__})
            answer = UNKNOWN
        if certain:
            # Hiding takes two models that agree; one alone only asks people.
            agreed = answer in CATEGORIES
            return replace(flag, action=action_for(i.settings.mode, score, certain=False, agreed=agreed))
        if answer == UNKNOWN:
            return flag if score >= FLAG_WITHOUT_JUDGE_AT else None
        if answer is None or answer not in i.settings.categories:
            return None
        return Finding("MODEL", answer, max(score, v.probs.get(answer, 0.0)), "FLAG", model=self.classifier.version)
