"""On-demand translation of one chat message into the reader's language
(AI-10 §3.3, "Translate" in the message menu).

Authorization: Messaging is asked for the message **with the reader's own
token**, so only someone who may read the message can translate it (community
channel permissions and DM participants alike). For community channels the
community's AI consent and per-channel opt-out are respected (Community is the
authority). Nothing is stored except a 24 h cache keyed by message version,
target language, model and prompt version; an edit changes the version, so a
stale translation is never served.
"""

from __future__ import annotations

import json
import time
from dataclasses import asdict, dataclass
from typing import Any

from redis.asyncio import Redis

from glitch_ai.clients.community import CommunityAuthz
from glitch_ai.opsflags import ops_flags
from glitch_ai.speech.languages import LanguageUnsupported, normalize, require
from interpreter.adapters.outbound.clients import MessagingOnBehalf, ProfileOnBehalf
from interpreter.application.translator import PROMPT_VERSION, Translated, Translator
from interpreter.domain.translation import MAX_SOURCE_CHARS
from interpreter.metrics import metrics

PROFILE = "interpreter.translate.message"
CACHE_TTL_S = 24 * 3600


class AiDisabled(Exception):
    """AI_DISABLED: the community did not consent to AI on this channel."""


class TooLong(Exception):
    """MESSAGE_TOO_LONG."""


@dataclass(frozen=True)
class TranslateInput:
    user_id: str
    bearer: str
    channel_id: str
    message_id: str
    target: str | None  # None = the reader's profile language


class TranslateMessage:
    def __init__(
        self,
        *,
        messages: MessagingOnBehalf,
        profiles: ProfileOnBehalf,
        community: CommunityAuthz,
        translator: Translator,
        redis: Redis,
    ) -> None:
        self._messages = messages
        self._profiles = profiles
        self._community = community
        self._translator = translator
        self._redis = redis

    async def target_language(self, bearer: str, requested: str | None) -> str:
        if requested:
            return require(requested)
        loc = normalize(await self._profiles.locale(bearer))
        if loc is None:
            raise LanguageUnsupported("profile language not set or not supported")
        return loc

    async def _check_policy(self, user_id: str, channel_id: str) -> None:
        d = await self._community.check(user_id, channel_id)
        if not d.community_id:
            return  # a DM: Messaging already decided who may read it
        if not d.allowed:
            raise PermissionError("channel not readable")
        if not await ops_flags.allowed("interpreter", d.community_id, channel_id):
            raise AiDisabled(channel_id)
        directory = await self._community.list_channels(d.community_id)
        if not directory.ai_enabled or channel_id in directory.ai_disabled_channel_ids:
            raise AiDisabled(channel_id)

    async def run(self, inp: TranslateInput) -> dict[str, Any]:
        started = time.perf_counter()
        outcome = "error"
        try:
            target = await self.target_language(inp.bearer, inp.target)
            msg = await self._messages.get(inp.bearer, inp.channel_id, inp.message_id)
            await self._check_policy(inp.user_id, inp.channel_id)
            if len(msg.body) > MAX_SOURCE_CHARS:
                raise TooLong(msg.id)
            model = self._translator.model_ref(PROFILE)
            key = f"interp:tr:{msg.id}:{msg.version}:{target}:{model}:{PROMPT_VERSION}"
            cached = await self._cache_get(key)
            if cached is not None:
                outcome = "cached"
                return self._view(msg.id, msg.version, cached, cached=True)
            t = await self._translator.translate(msg.body, target, profile=PROFILE, purpose="message")
            await self._cache_put(key, t)
            outcome = "same_language" if t.same_language else ("flagged" if t.flags else "ok")
            return self._view(msg.id, msg.version, t, cached=False)
        except LanguageUnsupported:
            outcome = "unsupported"
            raise
        finally:
            metrics.translations.labels("message", outcome).inc()
            metrics.translation_seconds.labels("message").observe(time.perf_counter() - started)

    @staticmethod
    def _view(message_id: str, version: int, t: Translated, *, cached: bool) -> dict[str, Any]:
        return {
            "message_id": message_id,
            "message_version": version,
            "source_language": t.source_language,
            "target_language": t.target_language,
            "translation": t.text,
            "same_language": t.same_language,
            "quality_flags": t.flags,
            "model": t.model,
            "ai_generated": not t.same_language,
            "cached": cached,
        }

    async def _cache_get(self, key: str) -> Translated | None:
        try:
            raw = await self._redis.get(key)
        except Exception:
            return None
        if not raw:
            return None
        try:
            return Translated(**json.loads(raw))
        except (ValueError, TypeError):
            return None

    async def _cache_put(self, key: str, t: Translated) -> None:
        try:
            await self._redis.set(key, json.dumps(asdict(t), ensure_ascii=False), ex=CACHE_TTL_S)
        except Exception:
            return
