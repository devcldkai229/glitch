"""Scene composer: coherent dialogues without a model, for volume.

A scene fixes its facts once (the item, the problem, the fix, the place, the
price ...) and then plays an arc from `corpus/composer/*_arcs.txt`: opener,
mini-exchanges drawn without repetition, ending. Each speaker keeps one way to
address people and one typing style (the persona's voice), so a conversation
reads as several people rather than one template.

The text is synthetic and grammar-based: it is right for product load, search,
graph, recommendation and intent/spam classification work. It is NOT a corpus
to pre-train a language model on; every turn carries labels (arc, intent,
sentiment, spam, source) so a training job can filter or weight it.
"""

from __future__ import annotations

import random
import re
from dataclasses import dataclass, field
from functools import lru_cache
from typing import Any

from . import lexicon as lx
from .core import PACK_ROOT

COMPOSER_VERSION = "composer.v1"
_DIR = PACK_ROOT / "corpus" / "composer"
_SPIN = re.compile(r"\[([^\[\]]*)\]")
_SLOT = re.compile(r"\{(\w+)\}")


@dataclass
class Arc:
    id: str
    kind: str
    weight: float
    intent: str
    sentiment: str
    openers: list[str] = field(default_factory=list)
    exchanges: list[str] = field(default_factory=list)
    endings: list[str] = field(default_factory=list)


@dataclass(frozen=True)
class Pack:
    items: list[str]
    probs: list[str]
    fixes: list[str]
    pros: list[str]
    cons: list[str]


@lru_cache(maxsize=4)
def arcs(lang: str) -> dict[str, list[Arc]]:
    out: dict[str, list[Arc]] = {}
    cur: Arc | None = None
    for raw in (_DIR / f"{lang}_arcs.txt").read_text(encoding="utf8").splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        if line.startswith("@arc "):
            _, aid, kind, weight, intent, sentiment = line.split()
            cur = Arc(aid, kind, float(weight), intent, sentiment)
            out.setdefault(kind, []).append(cur)
        elif cur is not None and line[1] == " ":
            {"O": cur.openers, "X": cur.exchanges, "E": cur.endings}[line[0]].append(line[2:])
        else:
            raise ValueError(f"{lang}_arcs.txt: cannot read {line[:60]!r}")
    return out


@lru_cache(maxsize=4)
def packs(lang: str) -> dict[str, Pack]:
    out = {}
    for raw in (_DIR / f"{lang}_topics.txt").read_text(encoding="utf8").splitlines():
        if not raw.strip() or raw.startswith("#"):
            continue
        key, *cols = [c.strip() for c in raw.split("|")]
        out[key] = Pack(*[[x.strip() for x in c.split(";") if x.strip()] for c in cols])
    return out


@lru_cache(maxsize=4)
def flavor(lang: str) -> tuple[list[str], list[str]]:
    """(prefixes, follow-on sentences): contextual colour that keeps short lines from repeating."""
    rows = [x for x in (_DIR / f"{lang}_flavor.txt").read_text(encoding="utf8").splitlines() if x[:2] in ("P ", "T ")]
    return [x[2:] for x in rows if x[0] == "P"], [x[2:] for x in rows if x[0] == "T"]


_QUESTION_VI = re.compile(r"(chưa|không|hả|sao|nhiêu|đâu|gì|nào|vậy ta|phải không)$")


def pack_for(topic: str, lang: str) -> Pack:
    table = packs(lang)
    return table[topic] if topic in table else table[topic.split(".", maxsplit=1)[0]]


DISH = {
    "vi": [
        "phở bò",
        "bún bò",
        "cơm tấm",
        "bánh mì",
        "bún đậu mắm tôm",
        "hủ tiếu",
        "mì Quảng",
        "bánh xèo",
        "lẩu Thái",
        "cháo lòng",
        "bún chả",
        "gỏi cuốn",
        "xôi gà",
        "cơm gà xối mỡ",
        "bánh tráng trộn",
        "ốc",
        "bánh cuốn",
        "mì cay",
        "gà rán",
        "chè",
        "bún riêu",
        "bánh canh cua",
        "trà sữa",
        "sushi",
        "cơm chiên",
        "bò kho",
    ],
    "en": [
        "ramen",
        "tacos",
        "pad thai",
        "pizza",
        "a burrito",
        "fried rice",
        "dumplings",
        "pasta",
        "curry",
        "a burger",
        "pho",
        "pancakes",
        "salad",
        "soup",
        "sushi",
        "shawarma",
        "mac and cheese",
    ],
}
PLACE = {
    "vi": [
        *lx.VN_PLACES,
        "Phú Nhuận",
        "Bình Thạnh",
        "Quận 7",
        "Hồ Tây",
        "Đống Đa",
        "Hà Đông",
        "Tân Bình",
        "chợ Bến Thành",
        "công viên Gia Định",
        "bờ kè",
        "Phạm Văn Đồng",
        "Ngã Tư Sở",
        "Sơn Trà",
        "chợ Đông Ba",
        "bến Ninh Kiều",
        "Thủ Dầu Một",
        "Mỹ Tho",
        "Rạch Giá",
    ],
    "en": [
        "the park",
        "downtown",
        "the library",
        "that cafe on 5th",
        "the waterfront",
        "the station",
        "the old market",
        "campus",
        "the community hall",
        "my place",
        "the river path",
        "the food court",
    ],
}
DAY = {
    "vi": ["thứ Hai", "thứ Ba", "thứ Tư", "thứ Năm", "thứ Sáu", "thứ Bảy", "Chủ nhật"],
    "en": ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"],
}
TIME = {
    "vi": ["7h", "8h", "8h30", "9h", "10h", "14h", "15h", "17h30", "18h", "19h", "19h30", "20h", "21h", "22h"],
    "en": ["8am", "9am", "10", "noon", "2pm", "4:30", "6pm", "7", "7:30pm", "9pm", "10pm"],
}
PRICE = {
    "vi": [
        "35k",
        "50k",
        "70k",
        "100k",
        "120k",
        "150k",
        "200k",
        "250k",
        "300k",
        "450k",
        "500k",
        "700k",
        "900k",
        "1tr2",
        "1tr5",
        "2tr",
        "3tr5",
        "5 triệu",
    ],
    "en": ["$5", "$10", "$15", "$20", "$35", "$50", "$75", "$100", "$150", "$200", "$350", "$500"],
}
ALL_VI = ["mn", "mọi người", "cả nhà", "ae", "mấy bạn", "anh em"]
DRIFT = {
    "vi": ["mà thôi nói chuyện khác đi", "à mà", "quên, lạc đề chút", "tiện đây", "mà nè", "đổi chủ đề xíu", "ủa mà"],
    "en": ["anyway", "off topic but", "oh also", "random but", "speaking of nothing", "btw"],
}
EMOJI = {
    "positive": ["😆", "🎉", "😍", "🔥", "✨", "🥰", "=))", ":D"],
    "negative": ["😭", "🥲", "😤", "😩", "haizz"],
    "neutral": ["🤔", "👀", "😅", ":v"],
    "mixed": ["😅", "🤔", "=))", "👀"],
    "spam": ["🔥"],
}
TEEN = {
    "không": ["ko", "k", "hok"],
    "được": ["đc", "dc"],
    "rồi": ["r", "rùi"],
    "biết": ["bt", "bít"],
    "vậy": ["v", "zậy"],
    "gì": ["j", "gì"],
    "với": ["vs"],
    "mọi người": ["mn", "mng"],
    "cũng": ["cx"],
    "nhưng mà": ["nma"],
    "bình thường": ["bth"],
    "người": ["ng"],
    "nhiều": ["nhìu"],
    "thôi": ["thui"],
    "luôn": ["lun"],
    "trời": ["trùi"],
}


def spin(r: random.Random, text: str) -> str:
    """Resolve [a|b|c] (nested) choices, innermost first."""
    while True:
        m = _SPIN.search(text)
        if not m:
            return re.sub(r"\s+([,.?!])", r"\1", re.sub(r"\s{2,}", " ", text)).strip(" ,")
        text = text[: m.start()] + r.choice(m.group(1).split("|")) + text[m.end() :]


_AGE = {"18-24": 21, "25-34": 29, "35-44": 39, "45-59": 52, "60-plus": 66}


def _address(r: random.Random, speakers: list[dict[str, Any]]) -> dict[str, tuple[str, str, str]]:
    """letter → (I, you, everyone). One choice per speaker for the whole session."""
    ages = {s["letter"]: _AGE.get(s["age_band"], 29) for s in speakers}
    mean = sum(ages.values()) / max(1, len(ages))
    out = {}
    young = all(a < 35 for a in ages.values())
    for s in speakers:
        gap = ages[s["letter"]] - mean
        everyone = r.choice(ALL_VI)
        if gap <= -9:
            out[s["letter"]] = ("em", r.choice(["anh", "chị", "anh/chị"]), r.choice(["mọi người", "cả nhà", "anh chị"]))
        elif gap >= 9:
            me = {"f": "chị", "m": "anh"}.get(s.get("gender", "x"), "mình")
            out[s["letter"]] = (me, "em", r.choice(["mấy em", "cả nhà", "mọi người"]))
        elif young and r.random() < 0.12:
            out[s["letter"]] = ("t", "m", r.choice(["ae", "mn", "tụi m"]))
        else:
            me, you = r.choice(
                [("mình", "bạn"), ("mình", "bạn"), ("tui", "ông"), ("tui", "bà"), ("tui", "bạn"), ("mình", "b")]
            )
            out[s["letter"]] = (me, you, everyone)
    return out


def _voice(r: random.Random, text: str, v: dict[str, str], vi: bool, sentiment: str) -> str:
    """Typing habits of one persona."""
    t = text
    formal = v.get("formality", "neutral")
    if vi and formal == "casual" and r.random() < 0.55:
        for k, alts in TEEN.items():
            if k in t and r.random() < 0.6:
                t = re.sub(rf"\b{k}\b", r.choice(alts), t)
    if not vi and formal == "casual":
        t = t[0].lower() + t[1:] if t and r.random() < 0.7 and not t[:2].isupper() else t
        for a, b in ((" you ", " u "), ("going to", "gonna"), ("to be honest", "tbh"), ("right now", "rn")):
            if r.random() < 0.25:
                t = t.replace(a, b)
    if formal == "careful" and t:
        t = t[0].upper() + t[1:]
        if t[-1].isalpha():
            t += "."
    p = v.get("punctuation", "standard")
    if vi and p != "minimal" and _QUESTION_VI.search(t.rstrip(".")):
        t = t.rstrip(".") + "?"
    if p == "minimal":
        t = t.rstrip(".").replace("?", "" if r.random() < 0.3 else "?")
        if r.random() < 0.4:
            t = t.replace(",", "")
    elif p == "expressive" and r.random() < 0.35:
        t = t.rstrip(".") + r.choice(["!!", "!!!", "...", " quá trời" if vi and sentiment == "positive" else "!", "~"])
    if vi:
        d = v.get("diacritics", "standard")
        drop = {"standard": 0.0, "occasional_omission": 0.12, "frequent_omission": 0.7}.get(d, 0.0)
        if r.random() < drop:
            t = lx.ascii_fold(t) if t.isascii() is False else t
    e = {"rare": 0.02, "occasional": 0.09, "frequent": 0.28}.get(v.get("emoji", "rare"), 0.05)
    if r.random() < e and not re.search(r"[=:][)v]|[^\w\s,.?!()'\"/%-]$", t):
        t += " " + r.choice(EMOJI.get(sentiment, EMOJI["neutral"]))
    if r.random() < 0.012 and len(t) > 12:  # a fat-finger swap, as people do
        i = r.randrange(2, len(t) - 2)
        if t[i].isalpha() and t[i + 1].isalpha():
            t = t[:i] + t[i + 1] + t[i] + t[i + 2 :]
    return t


def _slots(r: random.Random, pack: Pack, lang: str, names: list[str]) -> dict[str, str]:
    def two(xs: list[str]) -> list[str]:
        return r.sample(xs, 2) if len(xs) > 1 else [xs[0], xs[0]]

    (i1, i2), (p1, p2), (f1, f2) = two(pack.items), two(pack.probs), two(pack.fixes)
    (g1, g2), (b1, b2), (d1, d2) = two(pack.pros), two(pack.cons), two(DISH[lang])
    (y1, y2) = two(DAY[lang])
    return {
        "item": i1,
        "item2": i2,
        "prob": p1,
        "prob2": p2,
        "fix": f1,
        "fix2": f2,
        "pro": g1,
        "pro2": g2,
        "con": b1,
        "con2": b2,
        "dish": d1,
        "dish2": d2,
        "day": y1,
        "day2": y2,
        "place": r.choice(PLACE[lang]),
        "time": r.choice(TIME[lang]),
        "price": r.choice(PRICE[lang]),
        "n": str(r.randint(2, 9)),
        "name": r.choice(names),
    }


def _pick_kind(r: random.Random, intent: str, n: int, topic_share: float = 0.55) -> str:
    if intent == "announcement":
        return "announce"
    if intent == "short" or (n <= 3 and r.random() < 0.4):
        return "short"
    if r.random() < 0.004:
        return "spam"
    if intent == "casual_life":
        return "life" if r.random() < 0.85 else "topic"
    return "topic" if r.random() < topic_share + 0.35 else "life"


_PREFER = {
    "qa": ("help", "reco"),
    "sharing": ("share",),
    "discussion": ("debate", "sport", "money"),
    "planning": ("plan",),
}


def _scene(
    r: random.Random, kind: str, intent: str, lang: str, pack: Pack, speakers: list[dict[str, Any]], n: int
) -> tuple[list[tuple[str, str]], Arc]:
    """One arc: [(letter, raw text)] of about n turns."""
    table = arcs(lang)
    options = table[kind]
    liked = [a for a in options if a.id in _PREFER.get(intent, ())]
    arc = r.choice(liked) if liked and r.random() < 0.8 else r.choices(options, [a.weight for a in options])[0]
    letters = [s["letter"] for s in speakers]
    names = [s["name"].split()[-1] for s in speakers if s["name"].strip()] or ["Minh"]
    slots = _slots(r, pack, lang, names)
    opener = r.choice(letters)
    out: list[tuple[str, str]] = [(opener, r.choice(arc.openers))]
    pool = arc.exchanges[:]
    r.shuffle(pool)
    others = [x for x in letters if x != opener]
    want_end = n >= 4 and r.random() < 0.7
    while pool and others and len(out) < n - int(want_end):
        parts = pool.pop().split(" >> ")
        if len(others) < 2 and any(x.startswith("Y:") for x in parts):
            continue  # a third person speaks in this one
        a = r.choice(others)
        third = r.choice([x for x in others if x != a] or others)
        first_is_o = parts[0].startswith("O:")
        for k, part in enumerate(parts):
            who = a if (k % 2 == 0) != first_is_o else opener
            if part.startswith("Y:"):
                who = third
            out.append((who, part[2:] if part[:2] in ("O:", "Y:") else part))
            if len(out) >= n:
                break
        if r.random() < 0.3:
            opener, others = (r.choice(letters), others) if len(letters) > 2 else (opener, others)
            others = [x for x in letters if x != opener]
    if want_end and len(out) < n and arc.endings:
        e = r.choice(arc.endings)
        who = opener if e.startswith("O:") or not others else r.choice(others)
        out.append((who, e.removeprefix("O:")))
    done = []
    prefixes, tails = flavor(lang)
    colour = arc.kind not in ("announce", "spam")
    for idx, (who, raw) in enumerate(out):
        txt = raw
        if colour:
            x = r.random()
            if idx and x < 0.24:
                txt = f"{r.choice(prefixes)} {txt}"
            if len(raw) < 170 and r.random() < (0.42 if idx else 0.12):
                txt = f"{txt}{r.choice([', ', '. '])}{r.choice(tails)}"
        for _ in range(3):
            nxt = _SLOT.sub(lambda m: slots.get(m.group(1), m.group(0)), txt)
            if nxt == txt:
                break
            txt = nxt
        done.append((who, spin(r, txt)))
    return done, arc


def compose(
    r: random.Random,
    *,
    n: int,
    lang: str,
    topic: str,
    intent: str,
    speakers: list[dict[str, Any]],
    fact: str | None = None,
) -> list[dict[str, Any]]:
    """Turns [{s, t, arc, intent, sentiment}] for one session. `speakers` carry
    letter, name, age_band, gender, voice, write_lang."""
    by_letter = {s["letter"]: s for s in speakers}
    addr = _address(r, speakers)
    turns: list[dict[str, Any]] = []
    first = True
    seen: set[str] = set()
    guard = 0
    while len(turns) < n and guard < 40:
        guard += 1
        lg = lang if lang in ("vi", "en") else ("vi" if r.random() < 0.65 else "en")
        pack = pack_for(topic, lg)
        kind = _pick_kind(r, intent if first else "casual_life" if r.random() < 0.6 else "discussion", n)
        scene, arc = _scene(r, kind, intent, lg, pack, speakers, n - len(turns))
        for k, (who, raw) in enumerate(scene):
            me, you, every = addr[who]
            t = raw.replace("{me}", me).replace("{you}", you).replace("{all}", every)
            if k == 0 and not first and r.random() < 0.5:
                t = f"{r.choice(DRIFT[lg])}, {t}"
            if "{" in t or not t:
                continue
            if arc.kind == "spam" and k == 0:
                txt = t
            else:
                txt = _voice(r, t, by_letter[who]["voice"], lg == "vi", arc.sentiment)
            key = txt.casefold()
            if key in seen and len(key) > 14:
                continue  # nobody repeats a full sentence in one chat
            seen.add(key)
            turns.append(
                {
                    "s": who,
                    "t": txt,
                    "arc": arc.id,
                    "intent": arc.intent,
                    "sentiment": arc.sentiment,
                    "spam": arc.kind == "spam" and k == 0,
                    "lang": lg,
                }
            )
        first = False
        if arc.kind in ("announce", "short") and len(turns) >= max(1, n // 2):
            break
    if fact and speakers:
        pos = min(len(turns), 1)
        turns.insert(
            pos,
            {
                "s": turns[0]["s"] if turns else speakers[0]["letter"],
                "t": fact,
                "arc": "fact",
                "intent": "announcement",
                "sentiment": "neutral",
                "spam": False,
                "lang": "en" if lang == "en" else "vi",
            },
        )
    return turns
