"""HTTP calls to GLITCH authorities from AI services (shared by AI-10/AI-11).

Every call has a timeout and carries the trace context. Errors map to three
outcomes: NotFound (also "not allowed": existence is not revealed),
Unavailable (fail closed) and the value.
"""

from __future__ import annotations

from typing import Any

import httpx

from glitch_ai.tracing import client_span, inject


class NotFound(Exception):
    """Missing, deleted or not readable by this user."""


class Unavailable(Exception):
    """The authority did not answer; callers fail closed."""


async def send(http: httpx.AsyncClient, method: str, url: str, name: str, **kw: Any) -> httpx.Response:
    headers: dict[str, str] = dict(kw.pop("headers", {}) or {})
    with client_span(name, **{"http.request.method": method}) as span:
        inject(headers)
        try:
            resp = await http.request(method, url, headers=headers, **kw)
        except httpx.HTTPError as e:
            raise Unavailable(name) from e
        span.set_attribute("http.response.status_code", resp.status_code)
    if resp.status_code in (401, 403, 404, 410):
        raise NotFound(name)
    if resp.status_code >= 400:
        raise Unavailable(f"{name}: {resp.status_code}")
    return resp
