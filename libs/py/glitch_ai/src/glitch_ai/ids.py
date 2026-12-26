"""Identifiers shared by the AI services."""

from __future__ import annotations

import time
import uuid


def uuid7() -> str:
    """Time-ordered UUIDv7 (ids sort by creation, like the Go services)."""
    ms = int(time.time() * 1000)
    rand = uuid.uuid4().int & ((1 << 74) - 1)
    value = (ms << 80) | (0x7 << 76) | ((rand >> 62) << 64) | (0b10 << 62) | (rand & ((1 << 62) - 1))
    return str(uuid.UUID(int=value))
