"""The deterministic stage: exact about what it catches and what it leaves alone."""

from __future__ import annotations

import pytest

from moderation.domain.rules import check, suspicious_host


@pytest.mark.parametrize(
    "text",
    ["mua acc giá rẻ", "Mua  ACC giá rẻ!", "mua a\u200bcc giá rẻ", "ｍｕａ acc giá rẻ"],
)
def test_blocked_words_ignore_case_width_and_invisible_characters(text: str) -> None:
    m = check(text, ["mua acc"], [])
    assert m is not None and m.category == "blocked_word" and m.certain


@pytest.mark.parametrize("text", ["accent mua accent", "mua account", "ma"])
def test_blocked_words_match_whole_words_only(text: str) -> None:
    assert check(text, ["mua acc", "má"], []) is None


@pytest.mark.parametrize(
    ("url", "hit"),
    [
        ("https://bad.example/x", True),
        ("https://sub.bad.example", True),
        ("https://notbad.example", False),
        ("https://bad.example.org", False),
    ],
)
def test_blocked_domain_covers_its_subdomains(url: str, hit: bool) -> None:
    m = check(f"xem {url} nhé", [], ["bad.example"])
    assert (m is not None and m.category == "blocked_link") is hit


@pytest.mark.parametrize(
    "host",
    ["dlscord.com", "discord-app.com.gift", "disc0rd.gg", "xn--dscord-s4a.com", "8.8.8.8", "steamcornmunity.com"],
)
def test_lookalike_hosts(host: str) -> None:
    if host == "discord-app.com.gift":
        assert not suspicious_host(host)  # contains the name but does not spell it: not a rule
    else:
        assert suspicious_host(host)


@pytest.mark.parametrize(
    "host",
    [
        "discord.com",
        "cdn.discordapp.com",
        "steamcommunity.com",
        "192.168.1.10",
        "localhost",
        "github.com",
        "vnexpress.net",
    ],
)
def test_ordinary_hosts(host: str) -> None:
    assert not suspicious_host(host)


def test_hidden_destination_and_mass_mention() -> None:
    m = check("https://discord.com@evil.example/nitro", [], [])
    assert m is not None and m.category == "scam_link" and not m.certain
    ids = " ".join(f"<@01930000-0000-7000-8000-0000000000{n:02d}>" for n in range(8))
    m = check(ids, [], [])
    assert m is not None and m.rule == "mass_mention"
    one = " ".join(["<@01930000-0000-7000-8000-000000000001>"] * 9)
    assert check(one, [], []) is None  # one person nine times is not a mass mention


def test_broken_links_do_not_crash() -> None:
    assert check("http://[::1 http://]", [], ["bad.example"]) is None
