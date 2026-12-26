"""Softmax over a bge-m3 vector. Weights come from eval/train_classifier.py;
no numpy: 5 x 1024 products take well under a millisecond."""

from __future__ import annotations

import base64
import json
import math
import struct
from collections.abc import Sequence
from dataclasses import dataclass
from importlib import resources

OK = "ok"


@dataclass(frozen=True)
class Verdict:
    """Probability per label; `bad` is everything that is not ok."""

    probs: dict[str, float]

    @property
    def bad(self) -> float:
        return 1.0 - self.probs[OK]

    def top(self, categories: Sequence[str]) -> tuple[str, float]:
        """The strongest of the categories the community asked for."""
        best = max(categories, key=lambda c: self.probs.get(c, 0.0), default="")
        return best, self.probs.get(best, 0.0)


class Classifier:
    def __init__(self, version: str, embedding: str, labels: Sequence[str], weights: Sequence[Sequence[float]]) -> None:
        self.version = version
        self.embedding = embedding
        self.labels = tuple(labels)
        self.dimensions = len(weights[0]) - 1
        self._w = [tuple(row[:-1]) for row in weights]
        self._b = [row[-1] for row in weights]

    @classmethod
    def load(cls, name: str = "classifier.v1.json") -> Classifier:
        d = json.loads(resources.files("moderation.data").joinpath(name).read_text(encoding="utf8"))
        raw = base64.b64decode(d["weights_f32_b64"])
        cols = int(d["dimensions"]) + 1
        flat = struct.unpack(f"<{len(d['labels']) * cols}f", raw)
        rows = [flat[i : i + cols] for i in range(0, len(flat), cols)]
        return cls(d["version"], d["embedding"], d["labels"], rows)

    def predict(self, vector: Sequence[float]) -> Verdict:
        if len(vector) != self.dimensions:
            raise ValueError(f"expected {self.dimensions} dimensions, got {len(vector)}")
        norm = math.sqrt(math.sumprod(vector, vector)) or 1.0
        z = [math.sumprod(w, vector) / norm + b for w, b in zip(self._w, self._b, strict=True)]
        top = max(z)
        e = [math.exp(v - top) for v in z]
        total = sum(e)
        return Verdict({label: v / total for label, v in zip(self.labels, e, strict=True)})
