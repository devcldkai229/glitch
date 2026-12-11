"""Runtime switches operators set in Identity (GL-ADR-068, contracts/ops/platform-ops.md).

Stop a feature, turn a provider off, keep content local, cap a community's
budget. Read at most every 10 s; when Identity does not answer, the last
known values stay (none at start: everything on), so the operations center
being down never stops the product. Off without OPS_SERVICE_KEY.
"""

from __future__ import annotations

import logging
import os
import time
from typing import Any

import httpx

log = logging.getLogger("glitch_ai.ops")

TTL_S = 10.0
TIMEOUT_S = 1.5


class OpsFlags:
    def __init__(
        self, url: str = "", service_key: str = "", *, transport: httpx.AsyncBaseTransport | None = None
    ) -> None:
        self.url, self.service_key = url.rstrip("/"), service_key
        self.feature: str | None = None  # this process's use case, e.g. "lens"
        self._transport = transport
        self._values: dict[tuple[str, str, str], Any] = {}
        self._at: float | None = None

    @classmethod
    def from_env(cls) -> OpsFlags:
        return cls(
            os.environ.get("OPS_IDENTITY_URL", "").strip() or "http://127.0.0.1:8081",
            os.environ.get("OPS_SERVICE_KEY", "").strip(),
        )

    async def ensure(self) -> None:
        """Refresh when stale; never raises."""
        now = time.monotonic()
        if not self.service_key or (self._at is not None and now - self._at < TTL_S):
            return
        self._at = now  # one caller refreshes; the others use what is there
        try:
            async with httpx.AsyncClient(timeout=TIMEOUT_S, transport=self._transport) as http:
                resp = await http.get(
                    f"{self.url}/internal/v1/ops/flags", headers={"X-Glitch-Internal-Key": self.service_key}
                )
                resp.raise_for_status()
                self._values = {
                    (str(f["key"]), str(f["scope_type"]), str(f["scope_id"])): f["value"] for f in resp.json()["flags"]
                }
        except (httpx.HTTPError, ValueError, KeyError, TypeError) as e:
            log.warning("ops flags: keeping the last known values (%s)", type(e).__name__)

    def set_local(self, values: dict[tuple[str, str, str], Any]) -> None:
        """Test hook."""
        self._values = dict(values)

    def get(self, flag: str, scope_type: str = "global", scope_id: str = "") -> Any:
        return self._values.get((flag, scope_type, scope_id))

    def stopped(self, feature: str | None = None) -> bool:
        """Operators stopped all AI, or this feature, for everyone."""
        f = feature or self.feature
        return self.get("ai.enabled") is False or (f is not None and self.get(f"ai.feature.{f}") is False)

    async def allowed(self, feature: str, community_id: str, channel_id: str) -> bool:
        """The feature may run here. Checked where it is used, never where a
        worker cleans up after a community withdraws its consent: an
        operator's stop must be reversible."""
        await self.ensure()
        flag = f"ai.feature.{feature}"
        return not (
            self.stopped(feature)
            or self.get(flag, "community", community_id) is False
            or self.get(flag, "channel", channel_id) is False
        )

    def provider_off(self, provider: str) -> bool:
        return self.get("ai.enabled") is False or self.get(f"ai.provider.{provider}") is False

    @property
    def routing(self) -> str:
        v = self.get("ai.policy.routing")
        return v if isinstance(v, str) else "configured"

    def monthly_cap(self, community_id: str, default: int) -> int:
        for scope in (("community", community_id), ("global", "")):
            v = self.get("ai.budget.monthly_tokens", *scope)
            if isinstance(v, int) and not isinstance(v, bool) and v > 0:
                return v
        return default


ops_flags = OpsFlags.from_env()
