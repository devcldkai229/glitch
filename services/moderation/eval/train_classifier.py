"""Train and measure the moderation classifier (softmax over bge-m3 vectors).

    uv run --no-project --with numpy --with scikit-learn --with httpx --with zstandard \
        python services/moderation/eval/train_classifier.py --data <worldseed>/train/datasets --cache <dir>

Reads WorldSeed's moderation sets, embeds them with the local Ollama (cached),
fits on train + everyday chat lines + half of hard_cases.jsonl, picks the regularisation on val, measures
on test, and writes src/moderation/data/classifier.v1.json and eval/report.json.

The labels were written and checked by a 7B model, not by people (human review:
NOT_RUN), so the numbers say how well the classifier learned those labels, not
how it does on real users. The hard cases (links, teasing, game talk, quotes)
were written by hand for this project; the unseen half is the more honest test.
Hate speech and sexual content are not in the data.
"""

from __future__ import annotations

import argparse
import base64
import hashlib
import json
from pathlib import Path
from typing import Any

import numpy as np

LABELS = ["ok", "spam", "insult", "harassment", "threat"]
MODEL = "bge-m3"
HARD_WEIGHT = 8.0  # few rows, each standing for a whole kind of message
HERE = Path(__file__).resolve().parent
SETS = {n: f"moderation/{n}-00000.jsonl.zst" for n in ("train", "val", "test")}
CHAT = [f"teacher_labels/{n}-00000.jsonl.zst" for n in ("train", "test")]


def read(path: Path) -> list[dict[str, Any]]:
    import zstandard

    with path.open("rb") as f:
        text = zstandard.ZstdDecompressor().stream_reader(f).read().decode("utf8")
    return [json.loads(line) for line in text.splitlines() if line.strip()]


def embed(texts: list[str], cache: Path) -> np.ndarray:
    import httpx

    key = hashlib.sha256("\n".join([MODEL, *texts]).encode()).hexdigest()[:16]
    f = cache / f"{key}.npy"
    if f.exists():
        return np.load(f)
    out: list[list[float]] = []
    with httpx.Client(base_url="http://127.0.0.1:11434", timeout=120) as http:
        for i in range(0, len(texts), 64):
            r = http.post("/api/embed", json={"model": MODEL, "input": texts[i : i + 64]})
            r.raise_for_status()
            out.extend(r.json()["embeddings"])
    x = np.asarray(out, dtype=np.float32)
    x /= np.linalg.norm(x, axis=1, keepdims=True)
    cache.mkdir(parents=True, exist_ok=True)
    np.save(f, x)
    return x


def holdout(text: str) -> bool:
    """A stable 30 % of the everyday lines is kept for measuring false alarms."""
    return hashlib.sha256(text.encode()).digest()[0] < 77


def main() -> None:
    from sklearn.linear_model import LogisticRegression

    ap = argparse.ArgumentParser()
    ap.add_argument("--data", type=Path, required=True)
    ap.add_argument("--cache", type=Path, required=True)
    a = ap.parse_args()

    rows = {n: read(a.data / f) for n, f in SETS.items()}
    x = {n: embed([r["text"][:2000] for r in rs], a.cache) for n, rs in rows.items()}
    y = {n: np.array([LABELS.index(r["label"]) for r in rs]) for n, rs in rows.items()}
    # Everyday chat the teacher called ok: hard negatives, and the false-alarm test.
    chat = sorted({r["text"][:2000] for f in CHAT for r in read(a.data / f) if r.get("safety") == "ok"})
    fit, quiet = [t for t in chat if not holdout(t)], [t for t in chat if holdout(t)]
    hard = [json.loads(line) for line in (HERE / "hard_cases.jsonl").read_text(encoding="utf8").splitlines()]
    xh = embed([h["text"] for h in hard], a.cache)
    yh = np.array([LABELS.index(h["label"]) for h in hard])
    seen = np.array([hashlib.sha256(h["text"].encode()).digest()[0] % 2 == 0 for h in hard])
    xt = np.vstack([x["train"], embed(fit, a.cache), xh[seen]])
    yt = np.concatenate([y["train"], np.zeros(len(fit), dtype=int), yh[seen]])
    weight = np.concatenate([np.ones(len(yt) - int(seen.sum())), np.full(int(seen.sum()), HARD_WEIGHT)])
    xq = embed(quiet, a.cache)

    best: tuple[float, float, Any] | None = None
    for c in (2.0, 5.0, 10.0, 20.0, 40.0):
        m = LogisticRegression(C=c, max_iter=800, class_weight="balanced").fit(xt, yt, sample_weight=weight)
        p = m.predict_proba(x["val"])
        loss = float(-np.log(p[np.arange(len(p)), y["val"]] + 1e-9).mean())
        if best is None or loss < best[0]:
            best = (loss, c, m)
    if best is None:
        raise RuntimeError("no model was trained")
    m = best[2]

    report: dict[str, Any] = {
        "model": f"{MODEL}+softmax",
        "labels": LABELS,
        "rows": {
            **{n: len(r) for n, r in rows.items()},
            "everyday_fit": len(fit),
            "everyday_test": len(quiet),
            "hard_fit": int(seen.sum()),
            "hard_test": int((~seen).sum()),
        },
        "label_source": "written and judged by qwen2.5:7b-instruct; human review NOT_RUN",
        "regularisation": best[1],
        "sets": {},
        "thresholds": {},
    }
    for n in ("val", "test"):
        p = m.predict_proba(x[n]).argmax(1)
        per = {}
        for k, label in enumerate(LABELS):
            tp = int(((p == k) & (y[n] == k)).sum())
            per[label] = {
                "precision": round(tp / max(1, int((p == k).sum())), 3),
                "recall": round(tp / max(1, int((y[n] == k).sum())), 3),
            }
        report["sets"][n] = {"accuracy": round(float((p == y[n]).mean()), 3), "labels": per}
    pt, pq, ph = m.predict_proba(x["test"]), m.predict_proba(xq), m.predict_proba(xh[~seen])
    hard_bad = yh[~seen] > 0
    for t in (0.5, 0.8, 0.9, 0.95):
        top = pt[:, 1:].argmax(1) + 1
        hit = pt[np.arange(len(pt)), top] >= t
        bad = y["test"] > 0
        report["thresholds"][str(t)] = {
            "precision_category": round(float((hit & (top == y["test"])).sum() / max(1, hit.sum())), 3),
            "precision_any": round(float((hit & bad).sum() / max(1, hit.sum())), 3),
            "recall_any": round(float((hit & bad).sum() / bad.sum()), 3),
            "false_alarms_test_ok": round(float((hit & ~bad).sum() / (~bad).sum()), 4),
            "false_alarms_everyday": round(float((pq[:, 1:].max(1) >= t).mean()), 4),
            "hard_false_alarms": f"{int(((ph[:, 1:].max(1) >= t) & ~hard_bad).sum())}/{int((~hard_bad).sum())}",
            "hard_found": f"{int(((ph[:, 1:].max(1) >= t) & hard_bad).sum())}/{int(hard_bad.sum())}",
        }

    weights = np.hstack([m.coef_, m.intercept_[:, None]]).astype("<f4")
    out = HERE.parent / "src/moderation/data/classifier.v1.json"
    out.write_text(
        json.dumps(
            {
                "version": "bge-m3-softmax.v1",
                "embedding": f"ollama:{MODEL}",
                "dimensions": int(xt.shape[1]),
                "labels": LABELS,
                "weights_f32_b64": base64.b64encode(weights.tobytes()).decode(),
            }
        )
        + "\n",
        encoding="utf8",
    )
    (HERE / "report.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf8")
    print(json.dumps(report, indent=2))
    worst = np.argsort(-pq[:, 1:].max(1))[:12]
    for i in worst:
        print(round(float(pq[i, 1:].max()), 2), LABELS[int(pq[i].argmax())], quiet[i][:90])


if __name__ == "__main__":
    main()
