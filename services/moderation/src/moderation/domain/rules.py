"""Deterministic rules: they run first and keep running when AI is off."""

from __future__ import annotations

import ipaddress
import re
from collections.abc import Sequence
from dataclasses import dataclass

from moderation.domain.text import has_userinfo, host_of, normalize, urls

MAX_MENTIONS = 8
_MENTION = re.compile(r"<@([0-9a-fA-F-]{36})>")

# Names scammers imitate. The owner's own domains must stay in the allowed set.
_BRANDS: dict[str, tuple[str, ...]] = {
    "discord": ("discord.com", "discord.gg", "discordapp.com", "discord.new", "discord.media"),
    "steamcommunity": ("steamcommunity.com",),
    "steampowered": ("steampowered.com",),
    "paypal": ("paypal.com", "paypal.me"),
    "facebook": ("facebook.com",),
    "telegram": ("telegram.org", "telegram.me"),
    "vietcombank": ("vietcombank.com.vn",),
    "techcombank": ("techcombank.com", "techcombank.com.vn"),
    "microsoft": ("microsoft.com",),
}
_LOOKALIKE = str.maketrans({"0": "o", "1": "l", "3": "e", "4": "a", "5": "s", "7": "t"})


@dataclass(frozen=True)
class Match:
    """`certain`: the community's own list; it may hide by itself."""

    rule: str
    category: str
    score: float
    certain: bool = False


def check(text: str, blocked_words: Sequence[str], blocked_domains: Sequence[str]) -> Match | None:
    body = normalize(text)
    if any(_contains_word(body, w) for w in blocked_words):
        return Match("blocked_word", "blocked_word", 1.0, certain=True)
    links = urls(text)
    hosts = [host_of(u) for u in links]
    if any(_under(h, d) for h in hosts for d in blocked_domains):
        return Match("blocked_domain", "blocked_link", 1.0, certain=True)
    if any(has_userinfo(u) or suspicious_host(host_of(u)) for u in links):
        return Match("deceptive_link", "scam_link", 0.9)
    if len({m.lower() for m in _MENTION.findall(text)}) >= MAX_MENTIONS:
        return Match("mass_mention", "spam", 0.9)
    return None


def _contains_word(body: str, word: str) -> bool:
    w = normalize(word)
    return bool(w) and re.search(rf"(?<!\w){re.escape(w)}(?!\w)", body) is not None


def _under(host: str, domain: str) -> bool:
    d = domain.lower().strip().lstrip("*.").rstrip(".")
    return bool(d) and (host == d or host.endswith("." + d))


def suspicious_host(host: str) -> bool:
    if not host:
        return False
    try:
        return ipaddress.ip_address(host).is_global  # a bare public address; LAN and localhost are fine
    except ValueError:
        pass
    labels = host.split(".")
    if any(x.startswith("xn--") for x in labels):
        return True  # a name written in another alphabet
    for brand, official in _BRANDS.items():
        if any(_under(host, d) for d in official):
            return False
        for label in labels[:-1]:
            plain = label.replace("-", "").translate(_LOOKALIKE).replace("rn", "m").replace("vv", "w")
            if label != brand and (plain == brand or _one_edit(plain, brand)):
                return True
    return False


def _one_edit(a: str, b: str) -> bool:
    """a and b differ by one typed, missing or swapped letter."""
    if a == b or abs(len(a) - len(b)) > 1:
        return False
    i = 0
    while i < min(len(a), len(b)) and a[i] == b[i]:
        i += 1
    if len(a) == len(b):
        return a[i + 1 :] == b[i + 1 :] or (a[i : i + 2] == b[i : i + 2][::-1] and a[i + 2 :] == b[i + 2 :])
    long, short = (a, b) if len(a) > len(b) else (b, a)
    return long[i + 1 :] == short[i:]
