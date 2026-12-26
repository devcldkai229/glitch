"""Question detection (AI-3 §3.1): cheap filters first, the model only in the grey zone.

Pure functions: the detector feeds them a Messaging row and acts on the verdict.
"""

from __future__ import annotations

import re
from dataclasses import dataclass
from typing import Literal

from glitch_ai.clients.messaging import MessageRow

# GLITCH Assistant (Messaging message.AssistantUserID): its own replies are never questions.
ASSISTANT_USER_ID = "01930000-0000-7000-8000-00000000a551"

QUESTION_THRESHOLD = 0.6
DROP_THRESHOLD = 0.3
MAX_QUESTION_CHARS = 2000

_QUESTION_WORDS = re.compile(
    r"(?<!\w)(làm sao|làm thế nào|thế nào|tại sao|vì sao|có ai|ai biết|sao|help|how|why|what|where|"
    r"lỗi|error|bị|cách nào|có cách|giúp)(?!\w)",
    re.IGNORECASE,
)
_CODEISH = re.compile(r"```|Traceback \(most recent call last\)|Exception|panic:|\bat [\w.$]+\(|ERR!|error:", re.I)
_TRAILING = re.compile(r"[\s\W_]*$")

Verdict = Literal["skip", "question", "ambiguous"]


@dataclass(frozen=True)
class Detection:
    verdict: Verdict
    score: float
    reason: str = ""


def heuristic_score(text: str) -> float:
    t = text.strip()
    score = 0.0
    # Ends with "?" even when followed by emoji or spaces.
    tail = t[-12:]
    if "?" in tail and not _TRAILING.sub("", tail).endswith(("http", "www")):
        score += 0.4
    if _QUESTION_WORDS.search(t):
        score += 0.3
    if _CODEISH.search(t):
        score += 0.2
    if len(t) < 15:
        score -= 0.5
    return round(max(0.0, min(1.0, score)), 2)


def detect(row: MessageRow) -> Detection:
    """Rule order follows §3.1; channel mode is checked by the caller."""
    if not row.visible or row.body is None:
        return Detection("skip", 0.0, "not_visible")
    if row.kind != "USER" or not row.author_id or row.author_id == ASSISTANT_USER_ID:
        return Detection("skip", 0.0, "not_user")
    if row.thread_root_id or row.reply_to_id:
        # A reply is part of an ongoing conversation between people.
        return Detection("skip", 0.0, "conversation")
    if len(row.body) > MAX_QUESTION_CHARS:
        return Detection("skip", 0.0, "too_long")
    score = heuristic_score(row.body)
    if score >= QUESTION_THRESHOLD:
        return Detection("question", score)
    if score < DROP_THRESHOLD:
        return Detection("skip", score, "low_score")
    return Detection("ambiguous", score)
