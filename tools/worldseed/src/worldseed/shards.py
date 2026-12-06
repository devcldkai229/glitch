"""Bounded-memory JSONL shards (.jsonl.zst) with atomic writes and manifests."""

from __future__ import annotations

import hashlib
import json
import os
from collections.abc import Iterator
from pathlib import Path
from typing import Any

import zstandard as zstd

ROWS_PER_SHARD = 50_000


def _dumps(row: dict[str, Any]) -> str:
    return json.dumps(row, ensure_ascii=False, separators=(",", ":"), sort_keys=True, default=str)


class ShardWriter:
    """Writes `<dir>/<name>-00000.jsonl.zst` …; each shard is renamed into place when complete."""

    def __init__(self, directory: Path, name: str, rows_per_shard: int = ROWS_PER_SHARD) -> None:
        self.dir = directory
        self.name = name
        self.rows_per_shard = rows_per_shard
        self.dir.mkdir(parents=True, exist_ok=True)
        self.count = 0
        self.shards: list[dict[str, Any]] = []
        self._fh: Any = None
        self._tmp: Path | None = None
        self._in_shard = 0
        self._hash = hashlib.sha256()
        self._cctx = zstd.ZstdCompressor(level=6)

    def _open(self) -> None:
        idx = len(self.shards)
        self._final = self.dir / f"{self.name}-{idx:05d}.jsonl.zst"
        self._tmp = self._final.with_suffix(".tmp")
        self._raw = open(self._tmp, "wb")  # noqa: SIM115 - closed in _close
        self._fh = self._cctx.stream_writer(self._raw)
        self._in_shard = 0
        self._hash = hashlib.sha256()

    def _close(self) -> None:
        if self._fh is None:
            return
        self._fh.flush(zstd.FLUSH_FRAME)
        self._fh.close()
        if self._tmp is None:
            raise RuntimeError("shard closed twice")
        os.replace(self._tmp, self._final)
        self.shards.append({"file": self._final.name, "rows": self._in_shard, "sha256_raw": self._hash.hexdigest()})
        self._fh = None

    def write(self, row: dict[str, Any]) -> None:
        if self._fh is None:
            self._open()
        line = (_dumps(row) + "\n").encode()
        self._fh.write(line)
        self._hash.update(line)
        self._in_shard += 1
        self.count += 1
        if self._in_shard >= self.rows_per_shard:
            self._close()

    def close(self) -> dict[str, Any]:
        self._close()
        return {"name": self.name, "rows": self.count, "shards": self.shards}

    def __enter__(self) -> ShardWriter:
        return self

    def __exit__(self, *exc: object) -> None:
        if exc[0] is None:
            self.close()
        elif self._fh is not None:
            self._fh.close()
            if self._tmp and self._tmp.exists():
                self._tmp.unlink()


def read_rows(directory: Path, name: str) -> Iterator[dict[str, Any]]:
    for path in sorted(directory.glob(f"{name}-*.jsonl.zst")):
        dctx = zstd.ZstdDecompressor()
        with open(path, "rb") as f, dctx.stream_reader(f) as r:
            buf = b""
            while chunk := r.read(1 << 20):
                buf += chunk
                *lines, buf = buf.split(b"\n")
                for line in lines:
                    if line:
                        yield json.loads(line)
            if buf.strip():
                yield json.loads(buf)


def write_all(directory: Path, name: str, rows: Iterator[dict[str, Any]] | list[dict[str, Any]]) -> dict[str, Any]:
    with ShardWriter(directory, name) as w:
        for r in rows:
            w.write(r)
    return {"name": name, "rows": w.count, "shards": w.shards}


def verify_shard(path: Path, expected_sha: str) -> bool:
    h = hashlib.sha256()
    dctx = zstd.ZstdDecompressor()
    with open(path, "rb") as f, dctx.stream_reader(f) as r:
        while chunk := r.read(1 << 20):
            h.update(chunk)
    return h.hexdigest() == expected_sha
