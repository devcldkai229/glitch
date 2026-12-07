"""Public URL fetch with an SSRF guard (C3, plan §4.4).

- https only, port 443, no user:password, host names only (no IP literals);
- every DNS answer must be a global unicast address: private, loopback,
  link-local (cloud metadata 169.254.169.254), CGNAT, ULA, multicast and
  reserved ranges are refused;
- the connection goes to the vetted IP itself (TLS SNI and certificate check
  use the host name), so a second DNS answer cannot redirect it (rebinding);
- at most 3 redirects, each checked again; no cookie, no auth header;
- only text/html, text/plain and application/pdf, ≤ 10 MB, 15 s in total;
- robots.txt is honoured for the GLITCH-Lens agent.

Nothing here logs a URL, a host or content.
"""

from __future__ import annotations

import asyncio
import ipaddress
import re
import socket
import time
from collections.abc import Awaitable, Callable
from dataclasses import dataclass
from urllib.parse import urljoin, urlsplit, urlunsplit
from urllib.robotparser import RobotFileParser

import httpx

USER_AGENT = "GLITCH-Lens/1 (+https://glitch.local/lens-bot)"
ROBOTS_AGENT = "GLITCH-Lens"
MAX_REDIRECTS = 3
MAX_BYTES = 10 * 1024 * 1024
MAX_ROBOTS_BYTES = 512 * 1024
TOTAL_TIMEOUT_S = 15.0
ALLOWED_TYPES = frozenset({"text/html", "text/plain", "application/pdf"})
MAX_URL_LEN = 2048

_CGNAT = ipaddress.ip_network("100.64.0.0/10")
# IPv6 ranges that carry an IPv4 address (NAT64, 6to4, Teredo): a DNS64/NAT64
# network would route them to an internal IPv4 host. Refused outright.
_V6_EMBEDS_V4 = (
    ipaddress.ip_network("64:ff9b::/96"),
    ipaddress.ip_network("64:ff9b:1::/48"),
    ipaddress.ip_network("2002::/16"),
    ipaddress.ip_network("2001::/32"),
)
# Query parameters that carry a credential or a signature: such a URL is
# private to whoever holds it, and its title is shown to every reader.
_SECRET_QUERY = re.compile(
    r"(?i)(?:^|&)(?:x-amz-(?:signature|credential|security-token)|x-goog-(?:signature|credential)|"
    r"sig|signature|token|access_token|key|api_key|apikey|password|secret)="
)


def content_length(headers: httpx.Headers | dict[str, str]) -> int | None:
    """Content-Length as an int, or None when absent; ValueError when malformed."""
    raw = headers.get("content-length")
    if raw is None or raw == "":
        return None
    value = raw.strip()
    if not value.isdigit():
        raise ValueError("content-length")
    return int(value)


class UrlRejected(Exception):
    """The URL or something on the way to it is not allowed; `code` is bounded."""

    def __init__(self, code: str) -> None:
        super().__init__(code)
        self.code = code


class FetchFailed(Exception):
    """Network trouble or a server error: try again later."""


@dataclass(frozen=True)
class Page:
    url: str  # final URL after redirects
    content_type: str
    data: bytes
    etag: str | None
    last_modified: str | None


Resolver = Callable[[str], Awaitable[list[str]]]


async def system_resolve(host: str) -> list[str]:
    loop = asyncio.get_running_loop()
    try:
        infos = await loop.getaddrinfo(host, 443, type=socket.SOCK_STREAM)
    except socket.gaierror as e:
        raise UrlRejected("dns_failed") from e
    return list(dict.fromkeys(str(i[4][0]) for i in infos))


def ip_allowed(addr: str) -> bool:
    try:
        ip = ipaddress.ip_address(addr.split("%", 1)[0])
    except ValueError:
        return False
    if isinstance(ip, ipaddress.IPv6Address):
        if ip.ipv4_mapped is not None:
            ip = ip.ipv4_mapped
        elif any(ip in net for net in _V6_EMBEDS_V4):
            return False
    return bool(
        ip.is_global
        and not ip.is_multicast
        and not ip.is_reserved
        and not ip.is_loopback
        and not ip.is_link_local
        and not ip.is_private
        and not (isinstance(ip, ipaddress.IPv4Address) and ip in _CGNAT)
    )


def normalize(url: str) -> str:
    """Canonical https URL, or UrlRejected. Fragments dropped, host lower-cased (IDNA)."""
    url = (url or "").strip()
    if not url or len(url) > MAX_URL_LEN or any(c in url for c in "\r\n\t "):
        raise UrlRejected("invalid_url")
    try:
        parts = urlsplit(url)
        port = parts.port
    except ValueError as e:
        raise UrlRejected("invalid_url") from e
    if parts.scheme.lower() != "https":
        raise UrlRejected("scheme")
    if parts.username or parts.password or "@" in parts.netloc or _SECRET_QUERY.search(parts.query):
        raise UrlRejected("credentials")
    if port not in (None, 443):
        raise UrlRejected("port")
    host = (parts.hostname or "").rstrip(".")
    if not host:
        raise UrlRejected("invalid_url")
    try:
        ipaddress.ip_address(host)
        raise UrlRejected("ip_literal")
    except ValueError:
        pass
    try:
        host = host.encode("idna").decode("ascii").lower()
    except UnicodeError as e:
        raise UrlRejected("invalid_url") from e
    if "." not in host or host.endswith((".local", ".internal", ".localhost", ".lan", ".home.arpa")):
        raise UrlRejected("host")
    return urlunsplit(("https", host, parts.path or "/", parts.query, ""))


class SafeFetcher:
    def __init__(
        self, *, resolve: Resolver = system_resolve, transport: httpx.AsyncBaseTransport | None = None
    ) -> None:
        self._resolve = resolve
        self._http = httpx.AsyncClient(
            timeout=httpx.Timeout(TOTAL_TIMEOUT_S, connect=5.0),
            follow_redirects=False,
            trust_env=False,  # no proxy or netrc from the environment
            transport=transport,
        )

    async def _vetted_ip(self, host: str) -> str:
        addrs = await self._resolve(host)
        if not addrs or not all(ip_allowed(a) for a in addrs):
            raise UrlRejected("blocked_address")
        return addrs[0]

    async def _open(
        self, url: str, headers: dict[str, str], deadline: float, max_bytes: int, types: frozenset[str] | None
    ) -> tuple[int, httpx.Headers, bytes]:
        parts = urlsplit(url)
        host = parts.hostname or ""
        ip = await self._vetted_ip(host)
        target = urlunsplit(("https", f"[{ip}]" if ":" in ip else ip, parts.path or "/", parts.query, ""))
        req = self._http.build_request(
            "GET",
            target,
            headers={
                "Host": host,
                "User-Agent": USER_AGENT,
                "Accept": "text/html, text/plain, application/pdf",
                **headers,
            },
            extensions={"sni_hostname": host, "timeout": {"read": max(1.0, deadline - time.monotonic())}},
        )
        try:
            resp = await self._http.send(req, stream=True)
        except httpx.HTTPError as e:
            raise FetchFailed(type(e).__name__) from e
        try:
            if resp.status_code != 200 or types is None:
                return resp.status_code, resp.headers, b""
            ctype = resp.headers.get("content-type", "").split(";")[0].strip().lower()
            if ctype not in types:
                raise UrlRejected("content_type")
            try:
                declared = content_length(resp.headers)
            except ValueError as e:
                raise FetchFailed("bad_response") from e
            if declared is not None and declared > max_bytes:
                raise UrlRejected("too_large")
            buf = bytearray()
            async for part in resp.aiter_bytes():
                buf.extend(part)
                if len(buf) > max_bytes:
                    raise UrlRejected("too_large")
                if time.monotonic() > deadline:
                    raise FetchFailed("timeout")
            return 200, resp.headers, bytes(buf)
        except httpx.HTTPError as e:
            raise FetchFailed(type(e).__name__) from e
        finally:
            await resp.aclose()

    async def _robots_allow(self, url: str, deadline: float) -> bool:
        parts = urlsplit(url)
        robots = urlunsplit(("https", parts.netloc, "/robots.txt", "", ""))
        try:
            status, _, body = await self._open(robots, {}, deadline, MAX_ROBOTS_BYTES, frozenset({"text/plain"}))
        except UrlRejected:
            return True  # not a usable robots.txt (wrong type, too big): no rules
        if status in (401, 403):
            return False
        if status != 200:
            return True
        rp = RobotFileParser()
        rp.parse(body.decode("utf-8", errors="replace").splitlines())
        return rp.can_fetch(ROBOTS_AGENT, url)

    async def fetch(self, url: str, *, etag: str | None = None, last_modified: str | None = None) -> Page | None:
        """The page, or None when unchanged (304). UrlRejected: never retry as is."""
        deadline = time.monotonic() + TOTAL_TIMEOUT_S
        current = normalize(url)
        cond: dict[str, str] = {}
        if etag:
            cond["If-None-Match"] = etag
        elif last_modified:
            cond["If-Modified-Since"] = last_modified
        for _ in range(MAX_REDIRECTS + 1):
            if not await self._robots_allow(current, deadline):
                raise UrlRejected("robots_disallowed")
            status, headers, data = await self._open(current, cond, deadline, MAX_BYTES, ALLOWED_TYPES)
            if status == 304:
                return None
            if status in (301, 302, 303, 307, 308):
                loc = headers.get("location")
                if not loc:
                    raise UrlRejected("bad_redirect")
                current = normalize(urljoin(current, loc))
                cond = {}
                continue
            if status in (404, 410):
                raise UrlRejected("gone")
            if status in (401, 403):
                raise UrlRejected("forbidden")
            if status != 200:
                raise FetchFailed(f"http_{status}")
            ctype = headers.get("content-type", "").split(";")[0].strip().lower()
            return Page(current, ctype, data, headers.get("etag"), headers.get("last-modified"))
        raise UrlRejected("too_many_redirects")

    async def check(self, url: str) -> str:
        """At add time: normalized URL whose host resolves only to public addresses."""
        n = normalize(url)
        await self._vetted_ip(urlsplit(n).hostname or "")
        return n

    async def aclose(self) -> None:
        await self._http.aclose()
