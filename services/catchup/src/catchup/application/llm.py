"""Registry-backed model access (GL-ADR-030): task profiles, JSON output."""

from __future__ import annotations

import json
from typing import Any

from catchup.application.ports import LlmResult
from glitch_ai.providers.ports import ChatMessage
from glitch_ai.providers.registry import ProviderRegistry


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


def _strip_fence(text: str) -> str:
    t = text.strip()
    if t.startswith("```"):
        t = t.split("\n", 1)[1] if "\n" in t else ""
        t = t.rsplit("```", 1)[0]
    return t.strip()
