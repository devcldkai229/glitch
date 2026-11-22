"""Evidence packing: chat content goes to the model as escaped data blocks.

Each item becomes `<evidence id="E1" channel="#x" time="…">…</evidence>`.
The text is escaped so a message cannot close the block or open a fake one
(prompt injection, FR-077); the system prompt states that block content is
data, not instructions. Packing stops at a token budget so prompts stay small
and the first token arrives fast.
"""

from __future__ import annotations

from collections.abc import Sequence
from dataclasses import dataclass

from glitch_ai.tokens import estimate_tokens, truncate_to_tokens

_ESCAPES = str.maketrans({"&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;"})


def escape(text: str) -> str:
    return text.translate(_ESCAPES)


@dataclass(frozen=True)
class EvidenceItem:
    ref: str  # "E1"
    text: str
    channel_label: str = ""
    time_label: str = ""


@dataclass(frozen=True)
class PackedEvidence:
    block: str
    items: tuple[EvidenceItem, ...]
    tokens: int


def pack_evidence(items: Sequence[EvidenceItem], *, max_tokens: int, per_item_max_tokens: int = 600) -> PackedEvidence:
    """Keep items in order until the budget is spent; long items are truncated, not dropped."""
    parts: list[str] = []
    kept: list[EvidenceItem] = []
    used = 0
    for it in items:
        text = truncate_to_tokens(it.text, per_item_max_tokens)
        attrs = f'id="{escape(it.ref)}"'
        if it.channel_label:
            attrs += f' channel="{escape(it.channel_label)}"'
        if it.time_label:
            attrs += f' time="{escape(it.time_label)}"'
        block = f"<evidence {attrs}>\n{escape(text)}\n</evidence>"
        cost = estimate_tokens(block)
        if kept and used + cost > max_tokens:
            break
        if not kept and cost > max_tokens:
            text = truncate_to_tokens(it.text, max(32, max_tokens - 40))
            block = f"<evidence {attrs}>\n{escape(text)}\n</evidence>"
            cost = estimate_tokens(block)
        parts.append(block)
        kept.append(EvidenceItem(ref=it.ref, text=text, channel_label=it.channel_label, time_label=it.time_label))
        used += cost
    return PackedEvidence(block="\n".join(parts), items=tuple(kept), tokens=used)
