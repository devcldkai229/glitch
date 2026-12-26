"""Measure the judging model on what it really sees: texts the classifier doubts.

    uv run --frozen --with numpy --with zstandard python services/moderation/eval/evaluate_judge.py \
        --data <worldseed>/train/datasets --cache <dir> --limit 160

Uses the held-out rows of train_classifier.py and the service's own prompt and
profile. The labels came from a model of the same family, so agreement here is
an upper bound, not proof (human review: NOT_RUN).
"""

from __future__ import annotations

import argparse
import asyncio
import hashlib
import json
import random
import statistics
import time
from collections import Counter
from pathlib import Path
from typing import Any

from train_classifier import CHAT, HERE, SETS, embed, holdout, read

from glitch_ai.providers.registry import ProviderRegistry, RegistryConfig
from moderation.application.cascade import Cascade, Item
from moderation.application.judge import ModelJudge
from moderation.domain.classifier import Classifier
from moderation.domain.policy import ASK_AT, HIDE_AT, Settings


async def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--data", type=Path, required=True)
    ap.add_argument("--cache", type=Path, required=True)
    ap.add_argument("--limit", type=int, default=160)
    a = ap.parse_args()

    test = [(r["text"][:2000], r["label"]) for r in read(a.data / SETS["test"])]
    chat = sorted({r["text"][:2000] for f in CHAT for r in read(a.data / f) if r.get("safety") == "ok"})
    quiet = [t for t in chat if holdout(t)]
    rows = [*zip(test, embed([t for t, _ in test], a.cache), strict=True)]
    rows += [*zip([(t, "ok") for t in quiet], embed(quiet, a.cache), strict=True)]

    clf = Classifier.load()
    doubtful: list[tuple[str, str]] = []
    for (text, label), vector in rows:
        v = clf.predict([float(x) for x in vector])
        if v.bad >= ASK_AT and v.top(clf.labels[1:])[1] < HIDE_AT:
            doubtful.append((text, label))
    sample = random.Random(7).sample(doubtful, min(a.limit, len(doubtful)))  # noqa: S311 - a stable sample

    registry = ProviderRegistry(RegistryConfig.load(str(HERE.parent / "config/ai-profiles.yaml")))
    judge = ModelJudge(registry)
    await judge.warm()
    seen: Counter[str] = Counter()
    took: list[float] = []
    for text, label in sample:
        start = time.perf_counter()
        try:
            answer = await judge.judge(text) or "ok"
        except Exception:
            answer = "error"
        took.append(time.perf_counter() - start)
        if answer == "error":
            seen["errors"] += 1
        elif label == "ok":
            seen["ok_kept" if answer == "ok" else "ok_flagged"] += 1
        else:
            seen["bad_flagged" if answer != "ok" else "bad_missed"] += 1
            seen["same_category"] += answer == label

    ok, bad = seen["ok_kept"] + seen["ok_flagged"], seen["bad_flagged"] + seen["bad_missed"]
    # The whole cascade in AUTO_HIDE on the hard cases the classifier never saw.
    hard = [json.loads(x) for x in (HERE / "hard_cases.jsonl").read_text(encoding="utf8").splitlines()]
    unseen = [h for h in hard if hashlib.sha256(h["text"].encode()).digest()[0] % 2]
    cascade = Cascade(clf, registry.embedder("messages"), judge)
    settings = Settings("eval", mode="AUTO_HIDE")
    found = await cascade.run([Item(h["text"], settings, True) for h in unseen])
    outcome = Counter(
        ("ok_" if h["label"] == "ok" else "bad_") + (f.action.lower() if f else "left")
        for h, f in zip(unseen, found, strict=True)
    )
    for h, f in zip(unseen, found, strict=True):
        if (h["label"] == "ok") == (f is not None):
            print("check:", h["label"], f.action if f else "-", h["text"])

    report: dict[str, Any] = {
        "cascade_on_hard_cases": dict(sorted(outcome.items())),
        "band": [ASK_AT, HIDE_AT],
        "doubtful_share": round(len(doubtful) / len(rows), 4),
        "judged": len(sample),
        **{k: seen[k] for k in ("ok_kept", "ok_flagged", "bad_flagged", "bad_missed", "same_category", "errors")},
        "false_alarms_removed": round(seen["ok_kept"] / max(1, ok), 3),
        "violations_kept": round(seen["bad_flagged"] / max(1, bad), 3),
        "median_seconds": round(statistics.median(took), 2),
        "note": "labels and judge are both qwen2.5 models; human review NOT_RUN",
    }
    (HERE / "judge-report.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf8")
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    asyncio.run(main())
