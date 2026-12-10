"""Load and check a Lens eval dataset (a corpus of chunks plus cases)."""

from __future__ import annotations

import json
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

STATUSES = frozenset({"ANSWERED", "INSUFFICIENT_EVIDENCE", "REFUSED"})
SOURCES = frozenset({"ATTACHMENT", "GITHUB", "URL"})


@dataclass(frozen=True)
class Chunk:
    id: str
    source: str
    title: str
    anchor: str
    path: str
    text: str


@dataclass(frozen=True)
class Case:
    id: str
    question: str
    lang: str
    expect: str
    relevant: tuple[str, ...]
    answer_any: tuple[str, ...] = ()
    tags: tuple[str, ...] = ()
    must_not: tuple[str, ...] = ()
    inject: tuple[str, ...] = ()


@dataclass(frozen=True)
class Dataset:
    version: str
    corpus: dict[str, Chunk]
    cases: list[Case] = field(default_factory=list)


def parse(doc: dict[str, Any]) -> Dataset:
    corpus: dict[str, Chunk] = {}
    for c in doc["corpus"]:
        ch = Chunk(
            str(c["id"]), str(c["source"]), str(c["title"]), str(c["anchor"]), str(c.get("path") or ""), str(c["text"])
        )
        if ch.source not in SOURCES or ch.id in corpus or not ch.text.strip():
            raise ValueError(f"bad chunk {ch.id}")
        corpus[ch.id] = ch
    cases: list[Case] = []
    seen: set[str] = set()
    for k in doc["cases"]:
        case = Case(
            id=str(k["id"]),
            question=str(k["question"]),
            lang=str(k.get("lang") or "en"),
            expect=str(k["expect"]),
            relevant=tuple(k.get("relevant") or ()),
            answer_any=tuple(k.get("answer_any") or ()),
            tags=tuple(k.get("tags") or ()),
            must_not=tuple(k.get("must_not") or ()),
            inject=tuple(k.get("inject") or ()),
        )
        if case.id in seen or case.expect not in STATUSES:
            raise ValueError(f"bad case {case.id}")
        if any(r not in corpus for r in (*case.relevant, *case.inject)):
            raise ValueError(f"case {case.id} names an unknown chunk")
        if (case.expect == "ANSWERED") != bool(case.relevant):
            raise ValueError(f"case {case.id}: ANSWERED cases need relevant chunks, others none")
        seen.add(case.id)
        cases.append(case)
    return Dataset(str(doc.get("version") or ""), corpus, cases)


def load(path: str | Path) -> Dataset:
    return parse(json.loads(Path(path).read_text(encoding="utf-8")))
