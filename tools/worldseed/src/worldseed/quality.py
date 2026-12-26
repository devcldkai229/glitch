"""Automated quality gates for generated sessions. They flag and reject; they
do not certify human-level quality (human review is reported separately)."""

from __future__ import annotations

import hashlib
import re
import unicodedata
from dataclasses import dataclass, field

LINE_RE = re.compile(r"^\s*[-*]?\s*\**([a-h])\**\s*[|:]\s*(?:(\d{1,5})\s*\|)?\s*(.+?)\s*$")
VI_CHARS = set("ăâđêôơưáàảãạấầẩẫậắằẳẵặéèẻẽẹếềểễệíìỉĩịóòỏõọốồổỗộớờởỡợúùủũụứừửữựýỳỷỹỵ")
BANNED = [
    r"\bas an ai\b",
    r"là một (ai|trí tuệ nhân tạo|mô hình)",
    r"xin lỗi,? (tôi|mình) không thể",
    r"\blanguage model\b",
    r"^#{1,6}\s",
    r"\*\*",
    r"^(người|speaker|nhân vật)\s*[a-h]\b",
    r"```\s*$",
    r"<\|",
    r"\[(insert|tên|name)\]",
]
BANNED_RE = [re.compile(p, re.I | re.M) for p in BANNED]
SCRIPT_RE = {
    "ja": re.compile(r"[぀-ヿ一-鿿]"),
    "zh": re.compile(r"[一-鿿]"),
    "ko": re.compile(r"[가-힯]"),
    "th": re.compile(r"[฀-๿]"),
}
MAX_LEN = 4000


@dataclass
class Turn:
    speaker: str
    delay: int
    text: str


@dataclass
class Verdict:
    ok: bool
    turns: list[Turn] = field(default_factory=list)
    reasons: list[str] = field(default_factory=list)
    flags: list[str] = field(default_factory=list)


def fold(s: str) -> str:
    s = s.replace("đ", "d").replace("Đ", "D")
    return "".join(c for c in unicodedata.normalize("NFD", s.lower()) if unicodedata.category(c) != "Mn")


def parse(raw: str, letters: set[str]) -> tuple[list[Turn], int]:
    turns: list[Turn] = []
    junk = 0
    for line in raw.splitlines():
        if not line.strip() or line.strip() == "---":
            continue
        m = LINE_RE.match(line)
        if not m or m.group(1) not in letters:
            junk += 1
            continue
        text = unicodedata.normalize("NFKC", m.group(3)).strip().strip('"').strip()
        text = re.sub(r"^[A-ZĐ]\w{1,15}:\s+", "", text)  # stray "Name: " prefix
        if not text:
            junk += 1
            continue
        turns.append(Turn(m.group(1), int(m.group(2) or 20), unicodedata.normalize("NFC", text)[:MAX_LEN]))
    return turns, junk


def check(raw: str, letters: list[str], n_target: int, lang: str, fact_keyword: str | None) -> Verdict:
    turns, junk = parse(raw, set(letters))
    v = Verdict(ok=True, turns=turns)
    if len(turns) < max(1, int(n_target * 0.4)):
        v.reasons.append(f"too_few_turns:{len(turns)}/{n_target}")
    if len(turns) > max(4, int(n_target * 2.2)):
        v.turns = turns = turns[: int(n_target * 1.6) + 1]
        v.flags.append("trimmed")
    if junk > max(2, len(turns) // 3):
        v.reasons.append(f"junk_lines:{junk}")
    text = "\n".join(t.text for t in turns)
    for rx in BANNED_RE:
        if rx.search(text):
            v.reasons.append(f"banned:{rx.pattern[:24]}")
            break
    counts: dict[str, int] = {}
    for t in turns:
        k = fold(t.text)
        counts[k] = counts.get(k, 0) + 1
    if any(c > 2 and len(k) > 12 for k, c in counts.items()):
        v.reasons.append("repeated_line")
    sets = [set(fold(t.text).split()) for t in turns if len(t.text.split()) >= 5]
    similar = sum(
        1
        for i in range(len(sets))
        for j in range(i + 1, len(sets))
        if len(sets[i] & sets[j]) / max(1, len(sets[i] | sets[j])) > 0.6
    )
    if similar >= 3:
        v.reasons.append("looping")
    if len(turns) >= 4 and sum(1 for t in turns if "@" in t.text) / len(turns) > 0.4:
        v.reasons.append("mention_spam")
    if re.search(r"\w_\w+_|�", text):
        v.reasons.append("garbage_tokens")
    if lang not in ("ja", "zh") and SCRIPT_RE["zh"].search(text):
        v.reasons.append("cjk_leak")
    if lang in ("vi", "mixed"):
        vi_lines = sum(1 for t in turns if VI_CHARS & set(t.text.lower()))
        if turns and vi_lines / len(turns) < 0.25 and lang == "vi":
            v.flags.append("low_diacritics")  # allowed: unaccented writers exist
        if sum(1 for t in turns if re.search(r"\b(tôi)\b", t.text.lower())) > max(2, len(turns) // 3):
            v.reasons.append("formal_toi")
    elif lang in SCRIPT_RE:
        hits = sum(1 for t in turns if SCRIPT_RE[lang].search(t.text))
        if turns and hits / len(turns) < 0.5:
            v.reasons.append(f"wrong_script:{lang}")
    elif lang == "en":
        vi_lines = sum(1 for t in turns if len(VI_CHARS & set(t.text.lower())) >= 2)
        if turns and vi_lines / len(turns) > 0.3:
            v.reasons.append("wrong_language:vi_in_en")
    if (
        len(turns) >= 8
        and all(turns[i].speaker != turns[i - 1].speaker for i in range(1, len(turns)))
        and len({t.speaker for t in turns}) == 2
    ):
        v.flags.append("strict_alternation")
    if fact_keyword and fold(fact_keyword) not in fold(text):
        v.reasons.append("fact_missing")
    v.ok = not v.reasons
    return v


class MinHashIndex:
    """Near-duplicate detector over sessions (word 4-gram shingles, 64 perms, 16 bands × 4)."""

    def __init__(self, threshold: float = 0.55) -> None:
        self.threshold = threshold
        self.buckets: dict[tuple[int, int], list[tuple[int, ...]]] = {}

    @staticmethod
    def signature(text: str) -> tuple[int, ...] | None:
        words = fold(text).split()
        if len(words) < 12:
            return None  # short chats legitimately repeat
        shingles = {" ".join(words[i : i + 4]) for i in range(len(words) - 3)}
        sig = []
        for k in range(64):
            salt = k.to_bytes(2, "big")
            sig.append(
                min(int.from_bytes(hashlib.blake2b(salt + s.encode(), digest_size=8).digest(), "big") for s in shingles)
            )
        return tuple(sig)

    def is_dup_and_add(self, text: str) -> bool:
        sig = self.signature(text)
        if sig is None:
            return False
        for b in range(16):
            key = (b, hash(sig[b * 4 : (b + 1) * 4]))
            for other in self.buckets.get(key, []):
                if sum(x == y for x, y in zip(sig, other, strict=True)) / 64 >= self.threshold:
                    return True
        for b in range(16):
            self.buckets.setdefault((b, hash(sig[b * 4 : (b + 1) * 4])), []).append(sig)
        return False


def classify_style(text: str, lang: str) -> str:
    """Exclusive style label per message (rules applied in order)."""
    t = text.strip()
    letters = [c for c in t if c.isalpha()]
    if len(letters) < 2:
        return "nonlexical"
    low = t.lower()
    if lang in SCRIPT_RE and SCRIPT_RE[lang].search(t):
        return "other_language"
    has_vi = bool(VI_CHARS & set(low))
    words = re.findall(r"[a-zA-Z]+", fold(t))
    en_words = {
        "the",
        "and",
        "is",
        "it",
        "you",
        "i",
        "to",
        "of",
        "for",
        "this",
        "that",
        "with",
        "what",
        "but",
        "deploy",
        "bug",
        "deadline",
        "meeting",
        "game",
        "check",
        "ok",
        "lol",
        "nice",
        "team",
        "file",
        "link",
    }
    en_hits = sum(1 for w in words if w in en_words)
    teen = re.search(r"\b(ko|k0|j|z|dc|đc|r|ib|mn|ae|vs|bt|nma|cx|kh|hok|zậy|vậy|ui)\b", low) is not None
    if lang in ("vi", "mixed", "bilingual"):
        if has_vi and en_hits >= 2:
            return "vi_en_mixed"
        if teen and len(words) <= 14:
            return "vi_teencode"
        if has_vi:
            return "vi_standard"
        if en_hits >= max(2, len(words) // 2):
            return "en"
        return "vi_unaccented"
    if has_vi:
        return "vi_standard"
    return "en" if lang == "en" else "other_language"
