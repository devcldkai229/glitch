"""Registry-backed model access (GL-ADR-030): task profiles, JSON output,
embeddings that degrade to None (cards then fall back to BM25)."""

from __future__ import annotations

import json
import logging
from typing import Any

from glitch_ai.providers.ports import ChatMessage
from glitch_ai.providers.registry import ProviderRegistry
from qa.application.ports import LlmResult

log = logging.getLogger("qa.llm")

EMBED_PROFILE = "cards"


class LlmError(Exception):
    """No usable model output (every lane failed, or the JSON did not parse)."""


class RegistryLlm:
    def __init__(self, registry: ProviderRegistry) -> None:
        self.registry = registry

    async def json(self, task: str, *, system: str, user: str, schema: dict[str, Any]) -> LlmResult:
        chat = self.registry.chat(task)
        req = chat.request(
            [ChatMessage(role="user", content=user)],
            system=system,
            response_schema=schema,
            metadata={"task": task},
        )
        try:
            res = await chat.generate(req)
        except Exception as e:
            raise LlmError(task) from e
        parsed = res.parsed
        if parsed is None:
            try:
                parsed = json.loads(_strip_fence(res.text))
            except (ValueError, TypeError) as e:
                raise LlmError(f"{task}: invalid json") from e
        if not isinstance(parsed, dict):
            raise LlmError(f"{task}: not an object")
        return LlmResult(
            parsed=parsed,
            provider=res.provider,
            model_id=res.model_id,
            input_tokens=res.usage.input_tokens,
            output_tokens=res.usage.output_tokens,
        )

    async def _embed(self, text: str, kind: str) -> list[float] | None:
        try:
            out = await self.registry.embedder(EMBED_PROFILE).embed([text[:2000]], kind)  # type: ignore[arg-type]
        except Exception:
            log.warning("embedding unavailable")
            return None
        return out[0] if out else None

    async def embed_query(self, text: str) -> list[float] | None:
        return await self._embed(text, "query")

    async def embed_document(self, text: str) -> list[float] | None:
        return await self._embed(text, "document")

    @property
    def embed_model(self) -> tuple[str, int]:
        profile = self.registry.config.embeddings[EMBED_PROFILE]
        return profile.model, profile.dimensions


def _strip_fence(text: str) -> str:
    t = text.strip()
    if t.startswith("```"):
        t = t.split("\n", 1)[1] if "\n" in t else ""
        t = t.rsplit("```", 1)[0]
    return t.strip()
