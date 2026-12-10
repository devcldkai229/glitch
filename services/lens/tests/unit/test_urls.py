"""C3: public URLs. SSRF guard (private IPs, metadata, redirects into the
network, DNS rebinding, size, MIME, robots.txt), HTML parsing, the add use
case and the fetch worker."""

from __future__ import annotations

from typing import Any

import fakeredis.aioredis
import httpx
import pytest

from glitch_ai.guard.budget import WorkloadBudget, WorkloadLimit
from lens.adapters.outbound.web import MAX_BYTES, Page, SafeFetcher, UrlRejected, content_length, ip_allowed, normalize
from lens.adapters.postgres.store import ChannelSettings, SavedArtifact
from lens.application.parsing import detect_format, parse, parse_html
from lens.application.service import AlreadyBound, ConsentRequired, Forbidden, LensOff, LensService
from lens.application.urls import UrlBindings, UrlFetch
from lens.domain.model import ParseRejected
from tests.unit.fakes import FakeCommunity, FakeStore, FakeUsage, FakeVisibility, uid

PUBLIC = "93.184.216.34"


class DNS:
    def __init__(self, table: dict[str, list[str]]) -> None:
        self.table = table
        self.asked: list[str] = []

    async def __call__(self, host: str) -> list[str]:
        self.asked.append(host)
        answers = self.table.get(host)
        if answers is None:
            raise UrlRejected("dns_failed")
        if len(answers) > 1 and answers[0] == "rebind":  # first answer public, then internal
            self.table[host] = [answers[2]]
            return [answers[1]]
        return answers


def site(routes: dict[str, httpx.Response], seen: list[httpx.Request] | None = None) -> httpx.MockTransport:
    def handler(req: httpx.Request) -> httpx.Response:
        if seen is not None:
            seen.append(req)
        key = f"{req.headers['host']}{req.url.path}"
        if key in routes:
            return routes[key]
        if req.url.path == "/robots.txt":
            return httpx.Response(404)
        return httpx.Response(404)

    return httpx.MockTransport(handler)


HTML = httpx.Response(200, headers={"content-type": "text/html; charset=utf-8"}, content=b"<h1>Docs</h1><p>Hello</p>")


# -- static checks ----------------------------------------------------------------


@pytest.mark.parametrize(
    ("url", "code"),
    [
        ("http://example.com/", "scheme"),
        ("file:///etc/passwd", "scheme"),
        ("https://user:pw@example.com/", "credentials"),
        ("https://example.com:8443/", "port"),
        ("https://127.0.0.1/", "ip_literal"),
        ("https://[::1]/", "ip_literal"),
        ("https://169.254.169.254/latest/meta-data/", "ip_literal"),
        ("https://localhost/", "host"),
        ("https://printer.local/", "host"),
        ("https://metadata.google.internal/", "host"),
        ("https://exa mple.com/", "invalid_url"),
        ("https://bucket.s3.amazonaws.com/f.pdf?X-Amz-Signature=abc&X-Amz-Credential=x", "credentials"),
        ("https://example.com/doc?token=abc", "credentials"),
        ("https://example.com/doc?a=1&api_key=abc", "credentials"),
    ],
)
def test_normalize_refuses(url: str, code: str) -> None:
    with pytest.raises(UrlRejected) as e:
        normalize(url)
    assert e.value.code == code


def test_normalize_canonical_form() -> None:
    assert normalize("HTTPS://Example.COM:443/a?b=1#frag") == "https://example.com/a?b=1"
    assert normalize("https://example.com") == "https://example.com/"


@pytest.mark.parametrize(
    "addr",
    [
        "10.0.0.1",
        "172.16.5.4",
        "192.168.1.1",
        "127.0.0.1",
        "169.254.169.254",
        "100.64.0.1",
        "0.0.0.0",  # noqa: S104 - an address the guard must refuse, not a bind
        "224.0.0.1",
        "::1",
        "fd00::1",
        "fe80::1",
        "::ffff:10.0.0.1",
        "64:ff9b::a9fe:a9fe",  # NAT64 → 169.254.169.254
        "64:ff9b::a00:1",  # NAT64 → 10.0.0.1
        "2002:a9fe:a9fe::1",  # 6to4
        "2001:0:4136:e378:8000:63bf:3fff:fdd2",  # Teredo
    ],
)
def test_internal_addresses_are_blocked(addr: str) -> None:
    assert not ip_allowed(addr)


def test_public_addresses_are_allowed() -> None:
    assert ip_allowed(PUBLIC) and ip_allowed("2606:4700::1111")


def test_content_length_parsing() -> None:
    assert content_length({}) is None
    assert content_length({"content-length": "12"}) == 12
    for bad in ("abc", "-1", "1e9", "12, 12"):
        with pytest.raises(ValueError):
            content_length({"content-length": bad})


# -- fetch ----------------------------------------------------------------------------


async def test_fetch_connects_to_the_vetted_ip_with_sni_and_no_credentials() -> None:
    seen: list[httpx.Request] = []
    f = SafeFetcher(resolve=DNS({"docs.example.com": [PUBLIC]}), transport=site({"docs.example.com/guide": HTML}, seen))
    page = await f.fetch("https://docs.example.com/guide")
    assert page is not None and page.content_type == "text/html"
    req = seen[-1]
    assert req.url.host == PUBLIC  # the address that was checked, not a second lookup
    assert req.extensions["sni_hostname"] == "docs.example.com"
    assert "cookie" not in req.headers and "authorization" not in req.headers
    await f.aclose()


async def test_host_resolving_to_a_private_address_is_blocked() -> None:
    f = SafeFetcher(resolve=DNS({"intranet.example.com": ["10.1.2.3"]}), transport=site({}))
    with pytest.raises(UrlRejected) as e:
        await f.fetch("https://intranet.example.com/")
    assert e.value.code == "blocked_address"
    with pytest.raises(UrlRejected):
        await f.check("https://intranet.example.com/")


async def test_mixed_public_and_private_answers_are_blocked() -> None:
    f = SafeFetcher(resolve=DNS({"x.example.com": [PUBLIC, "169.254.169.254"]}), transport=site({}))
    with pytest.raises(UrlRejected):
        await f.fetch("https://x.example.com/")


async def test_dns_rebinding_after_the_add_check_is_blocked() -> None:
    dns = DNS({"evil.example.com": ["rebind", PUBLIC, "127.0.0.1"]})
    f = SafeFetcher(resolve=dns, transport=site({"evil.example.com/": HTML}))
    assert await f.check("https://evil.example.com/") == "https://evil.example.com/"
    with pytest.raises(UrlRejected) as e:
        await f.fetch("https://evil.example.com/")
    assert e.value.code == "blocked_address"


async def test_redirect_into_the_network_is_blocked() -> None:
    routes = {"a.example.com/": httpx.Response(302, headers={"location": "https://internal.example.com/admin"})}
    f = SafeFetcher(
        resolve=DNS({"a.example.com": [PUBLIC], "internal.example.com": ["192.168.0.10"]}), transport=site(routes)
    )
    with pytest.raises(UrlRejected) as e:
        await f.fetch("https://a.example.com/")
    assert e.value.code == "blocked_address"


async def test_redirect_to_http_or_an_ip_is_blocked() -> None:
    for loc, code in (("http://a.example.com/x", "scheme"), ("https://169.254.169.254/", "ip_literal")):
        routes = {"a.example.com/": httpx.Response(301, headers={"location": loc})}
        f = SafeFetcher(resolve=DNS({"a.example.com": [PUBLIC]}), transport=site(routes))
        with pytest.raises(UrlRejected) as e:
            await f.fetch("https://a.example.com/")
        assert e.value.code == code


async def test_redirect_chain_is_limited() -> None:
    routes = {f"a.example.com/{i}": httpx.Response(302, headers={"location": f"/{i + 1}"}) for i in range(10)}
    f = SafeFetcher(resolve=DNS({"a.example.com": [PUBLIC]}), transport=site(routes))
    with pytest.raises(UrlRejected) as e:
        await f.fetch("https://a.example.com/0")
    assert e.value.code == "too_many_redirects"


async def test_wrong_mime_and_oversize_are_refused() -> None:
    routes = {
        "a.example.com/app.exe": httpx.Response(
            200, headers={"content-type": "application/octet-stream"}, content=b"MZ"
        ),
        "a.example.com/big": httpx.Response(
            200, headers={"content-type": "text/plain"}, content=b"x" * (MAX_BYTES + 1)
        ),
    }
    f = SafeFetcher(resolve=DNS({"a.example.com": [PUBLIC]}), transport=site(routes))
    with pytest.raises(UrlRejected) as e:
        await f.fetch("https://a.example.com/app.exe")
    assert e.value.code == "content_type"
    with pytest.raises(UrlRejected) as e:
        await f.fetch("https://a.example.com/big")
    assert e.value.code == "too_large"


async def test_robots_txt_is_honoured() -> None:
    robots = httpx.Response(200, headers={"content-type": "text/plain"}, content=b"User-agent: *\nDisallow: /private")
    routes = {"a.example.com/robots.txt": robots, "a.example.com/private/x": HTML, "a.example.com/open": HTML}
    f = SafeFetcher(resolve=DNS({"a.example.com": [PUBLIC]}), transport=site(routes))
    with pytest.raises(UrlRejected) as e:
        await f.fetch("https://a.example.com/private/x")
    assert e.value.code == "robots_disallowed"
    assert await f.fetch("https://a.example.com/open") is not None


async def test_conditional_get_304_means_unchanged() -> None:
    seen: list[httpx.Request] = []
    routes = {"a.example.com/": httpx.Response(304)}
    f = SafeFetcher(resolve=DNS({"a.example.com": [PUBLIC]}), transport=site(routes, seen))
    assert await f.fetch("https://a.example.com/", etag='"v1"') is None
    assert seen[-1].headers["if-none-match"] == '"v1"'


# -- HTML parsing ------------------------------------------------------------------------


def test_html_parser_drops_scripts_and_splits_at_headings() -> None:
    html = b"""<html><head><title>t</title><script>steal()</script></head><body>
    <h1>Install</h1><p>Run <b>uv sync</b>.</p><style>p{}</style>
    <h2>Webhook</h2><p>Verify the HMAC.</p><noscript>enable js</noscript></body></html>"""
    p = parse_html(html)
    assert [s.anchor for s in p.segments] == ["#Install", "#Webhook"]
    assert "uv sync" in p.segments[0].text and "Verify the HMAC." in p.segments[1].text
    text = " ".join(s.text for s in p.segments)
    assert "steal" not in text and "enable js" not in text and "p{}" not in text
    assert p.parser == "html@1"


def test_html_routing_and_empty_pages() -> None:
    assert detect_format("text/html; charset=utf-8", "index") == "html"
    assert parse(b"<p>hi</p>", "text/html", "x", ocr=None, ocr_budget=0).parser == "html@1"
    with pytest.raises(ParseRejected):
        parse_html(b"<script>only()</script>")


# -- add use case and fetch worker ----------------------------------------------------------


class FakeFetcher:
    def __init__(self) -> None:
        self.pages: dict[str, Page | None] = {}
        self.reject: dict[str, str] = {}

    async def check(self, url: str) -> str:
        n = normalize(url)
        if n in self.reject:
            raise UrlRejected(self.reject[n])
        return n

    async def fetch(self, url: str, *, etag: str | None = None, last_modified: str | None = None) -> Page | None:
        if url in self.reject:
            raise UrlRejected(self.reject[url])
        return self.pages.get(url)


def world(lens_on: bool = True) -> Any:
    manager, reader, cid, ch = uid(), uid(), uid(), uid()
    store = FakeStore()
    if lens_on:
        store.settings[ch] = ChannelSettings(ch, cid, True, False, "v", 1)
    community = FakeCommunity(community_of={ch: cid}, readers={(manager, ch), (reader, ch)}, managers={(manager, ch)})
    svc = LensService(store=store, community=community, visibility=FakeVisibility(), ask_budget=FakeUsage(), ask_cap=0)  # type: ignore[arg-type]
    fetcher = FakeFetcher()
    return manager, reader, ch, store, UrlBindings(service=svc, fetcher=fetcher), fetcher


async def _add_url_source(store: FakeStore) -> None:
    async def add_url_source(**kw: Any) -> Any:
        if any(x.asset == kw["url"] and x.s.channel_id == kw["channel_id"] for x in store.sources.values()):
            return None
        sid = store.add_source(
            kw["channel_id"], kw["community_id"], kind="URL", granted_by=kw["granted_by"], asset=kw["url"]
        )
        return store.sources[sid].s

    store.add_url_source = add_url_source  # type: ignore[method-assign]


async def test_add_url_checks_consent_role_lens_and_duplicates() -> None:
    manager, reader, ch, store, urls, fetcher = world()
    await _add_url_source(store)
    with pytest.raises(ConsentRequired):
        await urls.add(manager, ch, url="https://docs.example.com/", consent=False)
    with pytest.raises(Forbidden):
        await urls.add(reader, ch, url="https://docs.example.com/", consent=True)
    src = await urls.add(manager, ch, url="https://Docs.Example.com/#x", consent=True)
    assert src.kind == "URL"
    with pytest.raises(AlreadyBound):
        await urls.add(manager, ch, url="https://docs.example.com/", consent=True)
    for code in ("blocked_address", "dns_failed"):  # one answer: no internal-hostname oracle
        fetcher.reject["https://intranet.example.com/"] = code
        with pytest.raises(UrlRejected) as e:
            await urls.add(manager, ch, url="https://intranet.example.com/", consent=True)
        assert e.value.code == "unreachable"
    m2, _, ch2, _, urls2, _ = world(lens_on=False)
    with pytest.raises(LensOff):
        await urls2.add(m2, ch2, url="https://docs.example.com/", consent=True)


class UrlStore(FakeStore):
    def __init__(self, url: str) -> None:
        super().__init__()
        self.sid = self.add_source(uid(), uid(), kind="URL", asset=url, state="PENDING")
        self.url = url
        self.synced: list[tuple[str, str | None]] = []
        self.deferred: list[str] = []

    async def due_url_sources(self, limit: int, every_s: int) -> list[tuple[str, str, str, str | None, str | None]]:
        return [(self.sid, "c", self.url, None, None)]

    async def mark_synced(self, source_id: str, ref: str, etag: str | None) -> None:
        self.synced.append((ref, etag))

    async def save_artifact(self, **kw: Any) -> Any:
        await super().save_artifact(**kw)
        return SavedArtifact("a1", 1, created=True)

    async def defer_source(self, source_id: str, seconds: float, error_code: str) -> None:
        self.deferred.append(error_code)


def _fetch_worker(store: UrlStore, fetcher: FakeFetcher) -> UrlFetch:
    budget = WorkloadBudget(fakeredis.aioredis.FakeRedis(), WorkloadLimit("lens.parse", 10, "day"))

    def parse_inline(data: bytes, ct: str, name: str, *, ocr_budget: int, timeout_s: float) -> Any:
        return parse(data, ct, name, ocr=None, ocr_budget=ocr_budget)

    return UrlFetch(store=store, fetcher=fetcher, parse_budget=budget, timeout_s=10, parse_fn=parse_inline)  # type: ignore[arg-type]


async def test_fetch_worker_stores_the_page_and_records_validators() -> None:
    url = "https://docs.example.com/guide"
    store, fetcher = UrlStore(url), FakeFetcher()
    fetcher.pages[url] = Page(url, "text/html", b"<h1>Guide</h1><p>Use Lens.</p>", '"e1"', None)
    assert await _fetch_worker(store, fetcher).run_once() == 1
    assert len(store.artifacts) == 1 and store.artifacts[0]["chunks"][0].anchor == "#Guide"
    assert store.synced == [("", '"e1"')]


async def test_fetch_worker_gone_page_stops_serving_and_down_site_defers() -> None:
    url = "https://docs.example.com/guide"
    store, fetcher = UrlStore(url), FakeFetcher()
    fetcher.reject[url] = "gone"
    await _fetch_worker(store, fetcher).run_once()
    assert store.states[store.sid] == ("ERROR", "url_gone")

    from lens.adapters.outbound.web import FetchFailed

    class Down(FakeFetcher):
        async def fetch(self, url: str, *, etag: str | None = None, last_modified: str | None = None) -> Page | None:
            raise FetchFailed("timeout")

    store2 = UrlStore(url)
    await _fetch_worker(store2, Down()).run_once()
    assert store2.deferred == ["url_unavailable"]


async def test_sync_now_authorizes_before_the_rate_limit_and_skips_attachments() -> None:
    manager, reader, ch, store, urls, _ = world()
    await _add_url_source(store)
    src = await urls.add(manager, ch, url="https://docs.example.com/", consent=True)
    scheduled: list[tuple[str, str | None]] = []
    gated: list[str] = []

    async def schedule_source(source_id: str, actor: str | None = None) -> None:
        scheduled.append((source_id, actor))

    async def gate() -> None:
        gated.append("hit")

    store.schedule_source = schedule_source  # type: ignore[attr-defined]
    svc = urls.service
    with pytest.raises(Forbidden):
        await svc.sync_now(reader, src.id, gate)
    assert gated == [] and scheduled == []  # a reader never spends the binding's limit
    await svc.sync_now(manager, src.id, gate)
    assert gated == ["hit"] and scheduled == [(src.id, manager)]  # the audit names who asked
    att = store.add_source(ch, store.settings[ch].community_id)
    from lens.adapters.postgres.store import NotFoundError

    with pytest.raises(NotFoundError):
        await svc.sync_now(manager, att, gate)
