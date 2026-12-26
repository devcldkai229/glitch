"""Answer rules (AI-3 §1, §3.2): evidence scope, citation check in code,
confidence fused with retrieval strength, secret detection for cards.
"""

from __future__ import annotations

import re
from collections.abc import Collection, Iterable
from dataclasses import dataclass
from typing import Any

SUGGEST = "SUGGEST"
PUBLIC_REPLY = "PUBLIC_REPLY"
OFF = "OFF"
MODES = (OFF, SUGGEST, PUBLIC_REPLY)

# Search fuses lexical and semantic rankings with RRF (k=60): a window ranked
# first by both scores 2/61, first by one 1/61.
_RRF_TOP = 2 / 61
# ES cosine _score = (1 + cos) / 2. Cards below cos 0.5 are noise; cos 0.9 is strong.
_CARD_FLOOR, _CARD_STRONG = 0.75, 0.95
CARD_DUPLICATE_SCORE = 0.96  # cos 0.92 (§3.4 step 4)
PUBLISH_CONFIDENCE = 0.75  # §3.4 step 5
NEGATIVE_FEEDBACK_REVIEW = 3  # §3.3: three 👎 send the linked cards to review


def evidence_scope(
    mode: str, channel_id: str, readable_ai_channels: Collection[str], member_channels: Collection[str] = ()
) -> list[str]:
    """Q5. SUGGEST: every channel the asker can read where AI may use content.
    PUBLIC_REPLY: the question's own channel plus `member_channels`, the ones
    every member of the community can read, so a public answer never reveals
    a channel one of its readers was shut out of."""
    if channel_id not in readable_ai_channels:
        return []
    if mode == PUBLIC_REPLY:
        return sorted({channel_id} | (set(member_channels) & set(readable_ai_channels)))
    return sorted(readable_ai_channels)


def public_safe(channel_id: str, sources: Iterable[str | None], member_channels: Collection[str]) -> bool:
    """Every source of a public answer is its own channel or one all members read."""
    return all(s is not None and (s == channel_id or s in member_channels) for s in sources)


def retrieval_strength(best_retrieval_score: float | None) -> float:
    if not best_retrieval_score or best_retrieval_score <= 0:
        return 0.0
    return min(1.0, best_retrieval_score / _RRF_TOP)


def card_strength(best_card_score: float | None) -> float:
    if not best_card_score or best_card_score <= _CARD_FLOOR:
        return 0.0
    return min(1.0, (best_card_score - _CARD_FLOOR) / (_CARD_STRONG - _CARD_FLOOR))


def fused_confidence(model_confidence: float, *, retrieval: float, card: float) -> float:
    """The model's self-rating is one signal (§3.2): weak support caps it."""
    support = max(retrieval, card)
    conf = max(0.0, min(1.0, float(model_confidence))) * (0.6 + 0.4 * support)
    return round(conf, 2)


_GROUP = re.compile(r"\[\s*([EKek]\d+(?:\s*[,;]\s*[EKek]\d+)*)\s*\]")
_REF = re.compile(r"([EKek])(\d+)")
_SPACES = re.compile(r"[ \t]{2,}")
_SPACE_BEFORE_PUNCT = re.compile(r"\s+([.,;:!?])")


@dataclass(frozen=True)
class CheckedAnswer:
    text: str
    cited: tuple[str, ...]


def check_citations(answer_md: str, allowed: Collection[str]) -> CheckedAnswer | None:
    """Keep only refs the model was given; None when no valid citation is left."""
    allowed_set = {a.upper() for a in allowed}
    cited: list[str] = []

    def repl(m: re.Match[str]) -> str:
        keep: list[str] = []
        for letter, n in _REF.findall(m.group(1)):
            ref = f"{letter.upper()}{int(n)}"
            if ref in allowed_set and ref not in keep:
                keep.append(ref)
        for ref in keep:
            if ref not in cited:
                cited.append(ref)
        return "".join(f"[{r}]" for r in keep)

    text = _GROUP.sub(repl, answer_md or "")
    text = _SPACE_BEFORE_PUNCT.sub(r"\1", _SPACES.sub(" ", text)).strip()
    if not cited or not text:
        return None
    return CheckedAnswer(text=text, cited=tuple(cited))


def strip_refs(text: str) -> str:
    """Public bot body: refs mean nothing to other readers."""
    out = _GROUP.sub("", text)
    return _SPACE_BEFORE_PUNCT.sub(r"\1", _SPACES.sub(" ", out)).strip()


ANSWER_SCHEMA: dict[str, Any] = {
    "type": "object",
    "properties": {
        "answerable": {"type": "boolean"},
        "confidence": {"type": "number", "minimum": 0, "maximum": 1},
        "answer_md": {"type": "string", "maxLength": 2400},
        "citations": {"type": "array", "items": {"type": "string"}, "maxItems": 8},
        "follow_up_question": {"type": ["string", "null"]},
    },
    "required": ["answerable", "confidence", "answer_md", "citations"],
    "additionalProperties": False,
}

CLASSIFY_SCHEMA: dict[str, Any] = {
    "type": "object",
    "properties": {"is_question": {"type": "boolean"}, "topic": {"type": "string", "maxLength": 60}},
    "required": ["is_question"],
    "additionalProperties": False,
}

CARD_SCHEMA: dict[str, Any] = {
    "type": "object",
    "properties": {
        "title": {"type": "string", "maxLength": 200},
        "question_canonical": {"type": "string", "maxLength": 600},
        "answer_steps_md": {"type": "string", "maxLength": 4000},
        "tags": {"type": "array", "items": {"type": "string", "maxLength": 32}, "maxItems": 8},
        "source_refs": {"type": "array", "items": {"type": "string"}, "maxItems": 20},
        "confidence": {"type": "number", "minimum": 0, "maximum": 1},
        "contains_secrets": {"type": "boolean"},
    },
    "required": [
        "title",
        "question_canonical",
        "answer_steps_md",
        "tags",
        "source_refs",
        "confidence",
        "contains_secrets",
    ],
    "additionalProperties": False,
}

# Credentials a resolved thread may contain (§3.4 step 3): a hit keeps the card a DRAFT.
_SECRET_PATTERNS = (
    re.compile(r"AKIA[0-9A-Z]{16}"),
    re.compile(r"-----BEGIN [A-Z ]*PRIVATE KEY-----"),
    re.compile(r"\beyJ[\w-]{8,}\.eyJ[\w-]{8,}\.[\w-]{8,}"),
    re.compile(r"\b(sk|pk|rk)[-_](live|test|proj)?[-_]?[A-Za-z0-9]{16,}"),
    re.compile(r"\bgh[pousr]_[A-Za-z0-9]{20,}"),
    re.compile(r"\bxox[abprs]-[A-Za-z0-9-]{10,}"),
    re.compile(r"(?i)\b(password|passwd|pwd|mật khẩu|secret|api[_-]?key|token)\s*[:=]\s*\S{4,}"),
    re.compile(r"(?i)postgres(ql)?://[^\s:/]+:[^\s@/]+@"),
)


def contains_secret(texts: Iterable[str]) -> bool:
    return any(p.search(t) for t in texts if t for p in _SECRET_PATTERNS)


def clamp_title(title: str) -> str:
    t = " ".join((title or "").split())
    return t[:200]


def normalize_tags(tags: Iterable[Any]) -> list[str]:
    out: list[str] = []
    for t in tags:
        s = "".join(ch for ch in str(t).strip().lower() if ch.isalnum() or ch in "-_ ")[:32].strip()
        if s and s not in out:
            out.append(s)
    return out[:8]
