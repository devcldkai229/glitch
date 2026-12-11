"""Core primitives: profiles, deterministic randomness and IDs, time.

Everything in the world layer is a pure function of (profile seed, label).
Two runs with the same config produce byte-identical world shards.
"""

from __future__ import annotations

import hashlib
import json
import random
import uuid
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta
from pathlib import Path
from typing import Any

PACK_ROOT = Path(__file__).resolve().parents[2]
REPO_ROOT = PACK_ROOT.parents[1]
SEED_ISSUER = "https://seed.glitch.local"
GENERATOR_VERSION = "worldseed-0.1.0"


@dataclass(frozen=True)
class Profile:
    name: str
    seed: int
    as_of: datetime
    targets: dict[str, int]
    # X profiles: dialogue comes from the composer, loaded next to M (vi/en only).
    composed: bool = False

    @property
    def start(self) -> datetime:
        return self.as_of - timedelta(days=int(self.targets["history_months"] * 30.44))

    def t(self, key: str) -> int:
        return int(self.targets[key])


def load_profile(name: str) -> Profile:
    path = PACK_ROOT / "configs" / f"{name.lower()}.json"
    raw = json.loads(path.read_text(encoding="utf8"))
    as_of = datetime.fromisoformat(raw["as_of"].replace("Z", "+00:00")).astimezone(UTC)
    return Profile(
        name=raw["profile"],
        seed=int(raw["seed"]),
        as_of=as_of,
        targets=dict(raw["targets"]),
        composed=bool(raw.get("composed", False)),
    )


def load_json(rel: str) -> Any:
    return json.loads((PACK_ROOT / rel).read_text(encoding="utf8"))


def rng(seed: int, *labels: object) -> random.Random:
    """Independent deterministic stream per label path."""
    h = hashlib.sha256(f"{seed}|{'|'.join(map(str, labels))}".encode()).digest()
    return random.Random(int.from_bytes(h[:16], "big"))


def uuid7_at(ts: datetime, key: str) -> str:
    """UUIDv7 whose time part is `ts` and random part is derived from `key`.

    Same (ts, key) → same id; ids sort by creation time like the Go services'.
    """
    ms = int(ts.timestamp() * 1000)
    rnd = int.from_bytes(hashlib.sha256(key.encode()).digest()[:10], "big")
    rand_a = (rnd >> 62) & 0xFFF
    rand_b = rnd & ((1 << 62) - 1)
    value = (ms << 80) | (0x7 << 76) | (rand_a << 64) | (0b10 << 62) | rand_b
    return str(uuid.UUID(int=value))


def det_bytes(key: str, n: int = 32) -> bytes:
    out = b""
    i = 0
    while len(out) < n:
        out += hashlib.sha256(f"{key}#{i}".encode()).digest()
        i += 1
    return out[:n]


def iso(ts: datetime) -> str:
    return ts.astimezone(UTC).isoformat().replace("+00:00", "Z")


def parse_ts(s: str) -> datetime:
    return datetime.fromisoformat(s.replace("Z", "+00:00"))


def clamp_time(ts: datetime, lo: datetime, hi: datetime) -> datetime:
    return max(lo, min(hi, ts))


def weighted_pick(r: random.Random, table: dict[str, float]) -> str:
    keys = list(table)
    return r.choices(keys, weights=[table[k] for k in keys], k=1)[0]


def largest_remainder(total: int, weights: dict[str, float]) -> dict[str, int]:
    """Split `total` into integer parts proportional to weights, summing exactly to total."""
    s = sum(weights.values()) or 1.0
    raw = {k: total * w / s for k, w in weights.items()}
    out = {k: int(v) for k, v in raw.items()}
    rest = total - sum(out.values())
    for k in sorted(raw, key=lambda k: raw[k] - out[k], reverse=True)[:rest]:
        out[k] += 1
    return out
