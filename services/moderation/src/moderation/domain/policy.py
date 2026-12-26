"""What a community asked for, and what a finding may do about it."""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Literal

Mode = Literal["OFF", "FLAG", "AUTO_HIDE"]
Action = Literal["FLAG", "HIDE"]
Stage = Literal["RULE", "CLASSIFIER", "MODEL"]

# Categories the classifier knows. Hate speech and sexual content are not in
# its training data, so they are not offered.
CATEGORIES = ("spam", "insult", "harassment", "threat")

# eval/report.json: at 0.95 the classifier alone still trips on a few harmless
# links and jokes (hard_false_alarms), so hiding also needs the judging model
# to agree. Below 0.5 the text is left alone.
HIDE_AT = 0.95
ASK_AT = 0.5
# When the judging model does not answer, only a rather sure classifier counts.
FLAG_WITHOUT_JUDGE_AT = 0.8

# Reasons of the report queue (Messaging, GL-ADR-056).
REASONS = {
    "spam": "SPAM",
    "scam_link": "SPAM",
    "blocked_link": "SPAM",
    "insult": "HARASSMENT",
    "harassment": "HARASSMENT",
    "threat": "VIOLENCE",
    "blocked_word": "OTHER",
}

MAX_WORDS = 200
MAX_DOMAINS = 200


@dataclass(frozen=True)
class Settings:
    community_id: str
    mode: Mode = "OFF"
    categories: tuple[str, ...] = CATEGORIES
    blocked_words: tuple[str, ...] = ()
    blocked_domains: tuple[str, ...] = ()
    version: int = 0
    updated_at: str | None = None
    updated_by: str | None = field(default=None, compare=False)


@dataclass(frozen=True)
class Finding:
    stage: Stage
    category: str
    score: float
    action: Action
    model: str | None = None

    @property
    def reason(self) -> str:
        return REASONS[self.category]


def action_for(mode: Mode, score: float, *, certain: bool, agreed: bool = False) -> Action:
    """Hiding needs AUTO_HIDE and either the community's own list (`certain`) or
    the classifier above HIDE_AT with the judging model agreeing (`agreed`)."""
    if mode == "AUTO_HIDE" and (certain or (agreed and score >= HIDE_AT)):
        return "HIDE"
    return "FLAG"
