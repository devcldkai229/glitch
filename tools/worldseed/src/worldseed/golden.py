"""Golden questions for Search / Ask evaluation, derived from the world's facts.

A fact is a statement planted in a channel (price, meeting time, deadline,
decision); a later fact can supersede it. The golden answer is always the
latest fact of a topic in that channel; superseded answers are listed as
`stale_answers` so an evaluator can penalise answering with an outdated value.
`answerable` is true only when the keyword really appears in a materialized
message of that channel (generation may not have reached every session).
"""

from __future__ import annotations

import json
from collections import defaultdict
from pathlib import Path
from typing import Any

from .shards import read_rows

TEMPLATES: dict[str, dict[str, str]] = {
    "price": {"vi": "Phí {topic} là bao nhiêu?", "en": "How much is the {topic}?"},
    "meeting": {"vi": "{topic} họp vào lúc nào?", "en": "When is the {topic} meeting?"},
    "deadline": {"vi": "Hạn chót của {topic} là khi nào?", "en": "When is the {topic} deadline?"},
    "decision": {"vi": "Nhóm đã chốt gì về {topic}?", "en": "What was decided about {topic}?"},
}


def question(kind: str, lang: str, topic: str) -> str:
    t = TEMPLATES.get(kind, TEMPLATES["decision"])
    return t.get(lang, t["en"]).format(topic=topic)


def split_statement(statement: str) -> tuple[str, str]:
    """Facts are stored as `topic|statement`."""
    topic, sep, text = statement.partition("|")
    return (topic.strip(), text.strip()) if sep else ("", statement.strip())


def build(
    facts: list[dict[str, Any]], community_ids: dict[int, str], channel_text: dict[str, str]
) -> list[dict[str, Any]]:
    by_topic: dict[tuple[str, str], list[dict[str, Any]]] = defaultdict(list)
    for f in facts:
        topic, _ = split_statement(f["statement"])
        by_topic[(f["channel_id"], topic or f["id"])].append(f)
    out: list[dict[str, Any]] = []
    for (channel_id, topic), group in sorted(by_topic.items()):
        group.sort(key=lambda f: f["effective_at"])
        latest = group[-1]
        text = channel_text.get(channel_id, "").casefold()
        out.append(
            {
                "id": latest["id"],
                "community_id": community_ids.get(int(latest["community_idx"])),
                "channel_id": channel_id,
                "lang": latest["lang"],
                "kind": latest["kind"],
                "question": question(latest["kind"], latest["lang"], topic),
                "answer": latest["answer"],
                "keyword": latest["keyword"],
                "stale_answers": sorted({f["answer"] for f in group[:-1]} - {latest["answer"]}),
                "as_of": latest["effective_at"],
                "answerable": bool(latest["keyword"]) and latest["keyword"].casefold() in text,
            }
        )
    return out


def write(out: Path) -> dict[str, Any]:
    facts = list(read_rows(out / "world", "facts"))
    community_ids = {int(c["idx"]): c["id"] for c in read_rows(out / "world", "communities")}
    wanted = {f["channel_id"] for f in facts}
    channel_text: dict[str, list[str]] = defaultdict(list)
    for m in read_rows(out / "operational" / "messaging", "messages"):
        if m.get("channel_id") in wanted and m.get("body_text"):
            channel_text[m["channel_id"]].append(m["body_text"])
    rows = build(facts, community_ids, {k: "\n".join(v) for k, v in channel_text.items()})
    path = out / "reports" / "golden.jsonl"
    path.parent.mkdir(parents=True, exist_ok=True)
    with open(path, "w", encoding="utf8") as f:
        for r in rows:
            f.write(json.dumps(r, ensure_ascii=False) + "\n")
    return {
        "file": str(path),
        "questions": len(rows),
        "answerable": sum(r["answerable"] for r in rows),
        "with_stale_answers": sum(bool(r["stale_answers"]) for r in rows),
    }
