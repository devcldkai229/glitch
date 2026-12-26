"""Sticker & animated emoji catalog: fetch licensed sources, normalize, catalog.

Sources (licenses verified 2026-11-27, see docs/stickers/LICENSES.md):
- Noto Animated Emoji (Google)  CC BY 4.0       googlefonts.github.io/noto-emoji-animation
- Helen INBT (inhabitants)      CC BY 4.0       github.com/inhabitants/stickers  credit "Sapiens Sintéticos"
- mssgs-stickers.com            "Free to use, with credit" (custom terms): apps + commercial + modify
                                allowed; not as a standalone pack giveaway; credit "Stickers by mssgs-stickers.com"
- GLITCH Vietnamese expressions  original work, CC BY 4.0, font Be Vietnam Pro (OFL 1.1)

Every file is normalized to a content-addressed WebP (`assets/{sha256}.webp`,
animated when the source is) plus a static 160px thumb (`thumbs/{sha256}.webp`).
Nothing is stored as Base64; the DB keeps only metadata and object keys.
The mssgs API key is read from MSSGS_API_KEY at run time and never written.
"""

from __future__ import annotations

import hashlib
import io
import json
import os
import time
import unicodedata
from collections.abc import Callable
from concurrent.futures import ThreadPoolExecutor
from datetime import UTC, datetime, timedelta
from functools import partial
from pathlib import Path
from typing import Any

import httpx

from .core import uuid7_at

FULL_PX = 320
THUMB_PX = 160
CATALOG_TS = datetime(2026, 11, 27, tzinfo=UTC)
UA = {"User-Agent": "glitch-worldseed-stickers/1.0 (local dev catalog build)"}

NOTO_API = "https://googlefonts.github.io/noto-emoji-animation/data/api.json"
NOTO_FILE = "https://fonts.gstatic.com/s/e/notoemoji/latest/{cp}/512.webp"
INBT_TREE = "https://api.github.com/repos/inhabitants/stickers/git/trees/main?recursive=1"
INBT_RAW = "https://raw.githubusercontent.com/inhabitants/stickers/main/{path}"
MSSGS_API = "https://mssgs-stickers.com/api/v1"
FONT_URL = "https://github.com/google/fonts/raw/main/ofl/bevietnampro/BeVietnamPro-ExtraBold.ttf"

# Themed mssgs packs chosen by the owner (whole packs, not samples).
MSSGS_PACKS = [
    "drama-cat",
    "cream-cat",
    "kitten-club",
    "capybara-patience",
    "frog-feelings",
    "little-bear-laughs",
    "little-bots",
    "game-mode",
    "duck-at-work",
    "busy-days",
    "on-duty",
    "chat-reactions",
]
MSSGS_VI = {
    "drama-cat": ("Mèo Drama", "meo"),
    "cream-cat": ("Mèo Kem", "meo"),
    "kitten-club": ("Hội Mèo Con", "meo"),
    "capybara-patience": ("Capybara Bình Tĩnh", "capybara"),
    "frog-feelings": ("Cảm Xúc Của Ếch", "ech"),
    "little-bear-laughs": ("Gấu Nhỏ Cười Lăn", "gau"),
    "little-bots": ("Robot Tí Hon", "robot"),
    "game-mode": ("Chế Độ Game", "gaming"),
    "duck-at-work": ("Vịt Đi Làm", "cong-so"),
    "busy-days": ("Ngày Bận Rộn", "cong-so"),
    "on-duty": ("Đang Trực", "cong-so"),
    "chat-reactions": ("Phản Ứng Nhanh", "phan-ung"),
}
NOTO_CATEGORY_VI = {
    "Smileys and emotions": ("Mặt cười & cảm xúc", "smileys"),
    "People": ("Con người", "people"),
    "Animals and nature": ("Động vật & thiên nhiên", "animals"),
    "Food and drink": ("Đồ ăn & thức uống", "food"),
    "Travel and places": ("Du lịch & địa điểm", "travel"),
    "Activities and events": ("Hoạt động & sự kiện", "activities"),
    "Objects": ("Đồ vật", "objects"),
    "Symbols": ("Biểu tượng", "symbols"),
    "Flags": ("Cờ", "flags"),
}

# English tag → Vietnamese search words (folded at index time). Covers the
# emotions/activities chat actually uses; untranslated tags stay searchable in English.
VI_WORDS: dict[str, list[str]] = {
    "hello": ["xin chào", "chào"],
    "hi": ["chào"],
    "wave": ["vẫy tay", "chào"],
    "bye": ["tạm biệt", "bái bai"],
    "greeting": ["chào hỏi"],
    "love": ["yêu", "thương"],
    "heart": ["tim", "yêu"],
    "kiss": ["hôn"],
    "hug": ["ôm"],
    "laugh": ["cười", "haha"],
    "lol": ["cười", "haha"],
    "happy": ["vui", "hạnh phúc"],
    "smile": ["cười", "mỉm cười"],
    "joy": ["vui"],
    "cry": ["khóc"],
    "sad": ["buồn"],
    "tears": ["khóc", "nước mắt"],
    "angry": ["giận", "tức"],
    "mad": ["tức", "điên"],
    "rage": ["nổi điên"],
    "ok": ["ok", "được"],
    "okay": ["ok", "được"],
    "yes": ["có", "ừ", "đúng"],
    "no": ["không"],
    "thanks": ["cảm ơn"],
    "thank you": ["cảm ơn"],
    "sorry": ["xin lỗi"],
    "please": ["làm ơn", "nhờ"],
    "sleep": ["ngủ"],
    "tired": ["mệt"],
    "sleepy": ["buồn ngủ"],
    "eat": ["ăn"],
    "food": ["đồ ăn", "ăn"],
    "hungry": ["đói"],
    "coffee": ["cà phê"],
    "drink": ["uống"],
    "work": ["làm việc", "công việc"],
    "office": ["văn phòng", "công sở"],
    "busy": ["bận"],
    "meeting": ["họp"],
    "deadline": ["deadline", "hạn chót"],
    "party": ["tiệc", "quẩy"],
    "celebrate": ["ăn mừng"],
    "congrats": ["chúc mừng"],
    "birthday": ["sinh nhật"],
    "wow": ["wow", "ồ"],
    "surprise": ["bất ngờ"],
    "shock": ["sốc"],
    "think": ["suy nghĩ"],
    "thinking": ["suy nghĩ"],
    "confused": ["bối rối", "ủa"],
    "cool": ["ngầu"],
    "fire": ["lửa", "cháy"],
    "cat": ["mèo"],
    "kitten": ["mèo con"],
    "frog": ["ếch"],
    "bear": ["gấu"],
    "duck": ["vịt"],
    "dog": ["chó", "cún"],
    "capybara": ["capybara", "chuột lang nước"],
    "robot": ["robot", "người máy"],
    "game": ["game", "chơi game"],
    "gaming": ["chơi game"],
    "win": ["thắng"],
    "lose": ["thua"],
    "music": ["nhạc"],
    "dance": ["nhảy"],
    "run": ["chạy"],
    "wait": ["đợi", "chờ"],
    "shy": ["ngại", "e thẹn"],
    "scared": ["sợ"],
    "fear": ["sợ"],
    "sick": ["ốm", "bệnh"],
    "cold": ["lạnh"],
    "hot": ["nóng"],
    "rain": ["mưa"],
    "sun": ["nắng"],
    "money": ["tiền"],
    "good": ["tốt", "giỏi"],
    "great": ["tuyệt"],
    "nice": ["hay", "đẹp"],
    "bad": ["tệ"],
    "help": ["giúp", "cứu"],
    "bored": ["chán"],
    "cute": ["dễ thương", "cute"],
    "relax": ["thư giãn"],
    "patience": ["kiên nhẫn"],
    "calm": ["bình tĩnh"],
}

# GLITCH original Vietnamese expression stickers: (text, colour, en meaning, keywords)
VN_EXPRESSIONS = [
    ("Chuẩn luôn!", "#2ec27e", "spot on", ["dung", "chuan", "yes", "agree"]),
    ("Hóng", "#f5c211", "waiting eagerly", ["hong", "cho", "waiting"]),
    ("Ok bạn ơi", "#3584e4", "ok buddy", ["ok", "dong y"]),
    ("Cảm ơn nha", "#e66100", "thanks", ["cam on", "thanks"]),
    ("Xin lỗi nha", "#9141ac", "sorry", ["xin loi", "sorry"]),
    ("Cười xỉu", "#f66151", "dying of laughter", ["cuoi", "haha", "lol"]),
    ("Ủa alo?", "#62a0ea", "wait what?", ["ua", "confused", "hoi"]),
    ("Đỉnh nóc kịch trần", "#c01c28", "top tier", ["dinh", "xin", "great"]),
    ("Thôi xong", "#5e5c64", "it's over", ["thoi xong", "fail"]),
    ("Căng đét", "#e01b24", "intense", ["cang", "tense"]),
    ("Tuyệt vời", "#26a269", "awesome", ["tuyet voi", "great"]),
    ("Ngủ ngon", "#1a5fb4", "good night", ["ngu ngon", "night", "sleep"]),
    ("Chúc mừng!", "#f6d32d", "congrats", ["chuc mung", "congrats", "party"]),
    ("Đi ăn không?", "#ff7800", "wanna eat?", ["an", "food", "hungry"]),
    ("Đợi tí", "#77767b", "hold on", ["doi", "wait"]),
    ("Khóc thét", "#99c1f1", "crying loudly", ["khoc", "cry", "sad"]),
    ("Thương lắm", "#ed333b", "love you lots", ["thuong", "yeu", "love"]),
    ("Không nha", "#a51d2d", "nope", ["khong", "no"]),
    ("Gét gô!", "#33d17a", "let's go", ["let's go", "di thoi"]),
    ("Xịn xò", "#c061cb", "fancy", ["xin", "cool"]),
    ("Bó tay", "#865e3c", "I give up", ["bo tay", "give up"]),
    ("Cố lên!", "#e5a50a", "you got this", ["co len", "fighting"]),
    ("Tới công chuyện", "#813d9c", "here we go", ["cong chuyen", "trouble"]),
    ("Hết nước chấm", "#1c71d8", "flawless", ["het nuoc cham", "perfect"]),
]


def fold(s: str) -> str:
    """Lowercase, strip Vietnamese diacritics (đ→d): search matches with or without accents."""
    s = unicodedata.normalize("NFD", s.lower()).replace("đ", "d").replace("Đ", "d")
    return "".join(c for c in s if unicodedata.category(c) != "Mn").strip()


def keywords(*parts: Any) -> list[str]:
    out: list[str] = []
    for p in parts:
        for w in p if isinstance(p, list | tuple) else [p]:
            if not w:
                continue
            k = fold(str(w).replace(":", " ").replace("_", " ").strip())
            if k and k not in out:
                out.append(k)
            for vi in VI_WORDS.get(str(w).lower(), []):
                fk = fold(vi)
                if fk not in out:
                    out.append(fk)
    return out[:40]


# Animated stickers stay well under the schema cap (5 MiB) so chat stays light.
MAX_BYTES = 1_500_000


def encode_webp(frames: list[Any], durations: list[int]) -> bytes:
    """Encode frames as WebP within MAX_BYTES: lower quality first, then halve the frame rate."""
    from PIL import Image

    def enc(fr: list[Any], du: list[int], q: int) -> bytes:
        buf = io.BytesIO()
        if len(fr) > 1:
            fr[0].save(
                buf,
                "WEBP",
                save_all=True,
                append_images=fr[1:],
                duration=du,
                loop=0,
                quality=q,
                method=4,
                lossless=False,
            )
        else:
            fr[0].save(buf, "WEBP", quality=q, method=4)
        return buf.getvalue()

    q = 88 if len(frames) == 1 else 78
    data = enc(frames, durations, q)
    for _ in range(6):
        if len(data) <= MAX_BYTES:
            break
        if q > 50:
            q -= 14
        elif len(frames) > 12:
            frames = frames[::2]
            durations = [a + b for a, b in zip(durations[::2], [*durations[1::2], 0], strict=False)]
        else:
            frames = [f.resize((f.width * 3 // 4, f.height * 3 // 4), Image.Resampling.LANCZOS) for f in frames]
        data = enc(frames, durations, q)
    return data


def _must(path: Path | None) -> Path:
    """An index file must exist upstream; a 404 there means the source moved."""
    if path is None:
        raise SystemExit("sticker source index not found (404)")
    return path


class Builder:
    """Downloads with a resumable cache, normalizes to WebP, accumulates the catalog."""

    def __init__(self, root: Path, log: Callable[[str], None]) -> None:
        self.root = root
        self.raw = root / "raw"
        self.assets = root / "assets"
        self.thumbs = root / "thumbs"
        for d in (self.raw, self.assets, self.thumbs):
            d.mkdir(parents=True, exist_ok=True)
        self.log = log
        self.http = httpx.Client(timeout=60, follow_redirects=True, headers=UA)
        self.packs: list[dict[str, Any]] = []
        self.stickers: list[dict[str, Any]] = []

    def get(self, url: str, dest: Path, headers: dict[str, str] | None = None) -> Path | None:
        """Cached download; None when the source has no such file (404)."""
        if dest.exists() and dest.stat().st_size > 0:
            return dest
        dest.parent.mkdir(parents=True, exist_ok=True)
        for attempt in range(5):
            try:
                r = self.http.get(url, headers=headers)
                if r.status_code == 429:
                    time.sleep(min(60, 5 * (attempt + 1)))
                    continue
                if r.status_code == 404:
                    return None
                r.raise_for_status()
                tmp = dest.with_suffix(dest.suffix + ".part")
                tmp.write_bytes(r.content)
                os.replace(tmp, dest)
                return dest
            except httpx.HTTPError:
                if attempt == 4:
                    raise
                time.sleep(2 * (attempt + 1))
        raise RuntimeError(f"download failed: {url}")

    def shrink_oversized(self) -> int:
        """Re-encode catalog entries over MAX_BYTES from their own WebP (no network)."""
        from PIL import Image, ImageSequence

        n = 0
        for st in self.stickers:
            if st["size_bytes"] <= MAX_BYTES:
                continue
            old = self.assets / f"{st['sha256']}.webp"
            with Image.open(old) as im:
                frames, durations = [], []
                for fr in ImageSequence.Iterator(im):
                    frames.append(fr.convert("RGBA"))
                    durations.append(max(20, int(fr.info.get("duration", 80) or 80)))
            if sum(1 for o in self.stickers if o["sha256"] == st["sha256"]) == 1:
                old.unlink()
            data = encode_webp(frames, durations)
            sha = hashlib.sha256(data).hexdigest()
            (self.assets / f"{sha}.webp").write_bytes(data)
            st.update(
                object_key=f"stickers/{sha}.webp",
                sha256=sha,
                size_bytes=len(data),
                width=frames[0].width,
                height=frames[0].height,
            )
            n += 1
        return n

    def normalize(self, src: Path) -> dict[str, Any]:
        """Source image → content-addressed animated/static WebP at FULL_PX + static thumb."""
        from PIL import Image, ImageSequence

        im = Image.open(src)
        frames, durations = [], []
        for fr in ImageSequence.Iterator(im):
            f = fr.convert("RGBA")
            f.thumbnail((FULL_PX, FULL_PX), Image.Resampling.LANCZOS)
            frames.append(f)
            durations.append(max(20, int(fr.info.get("duration", im.info.get("duration", 80)) or 80)))
        animated = len(frames) > 1
        data = encode_webp(frames, durations)
        sha = hashlib.sha256(data).hexdigest()
        full = self.assets / f"{sha}.webp"
        if not full.exists():
            full.write_bytes(data)
        thumb_img = frames[0].copy()
        thumb_img.thumbnail((THUMB_PX, THUMB_PX), Image.Resampling.LANCZOS)
        tbuf = io.BytesIO()
        thumb_img.save(tbuf, "WEBP", quality=82, method=4)
        tdata = tbuf.getvalue()
        tsha = hashlib.sha256(tdata).hexdigest()
        thumb = self.thumbs / f"{tsha}.webp"
        if not thumb.exists():
            thumb.write_bytes(tdata)
        return {
            "object_key": f"stickers/{sha}.webp",
            "thumb_object_key": f"stickers/thumbs/{tsha}.webp",
            "sha256": sha,
            "size_bytes": len(data),
            "width": frames[0].width,
            "height": frames[0].height,
            "animated": animated,
            "format": "WEBP",
            "content_type": "image/webp",
        }

    def add_pack(self, **p: Any) -> dict[str, Any]:
        p["id"] = uuid7_at(CATALOG_TS, f"sticker-pack:{p['slug']}")
        p["position"] = len(self.packs)
        self.packs.append(p)
        return p

    def add_sticker(self, pack: dict[str, Any], key: str, src: Path | None, **meta: Any) -> None:
        if src is None:
            self.log(f"skip {key}: source file missing")
            return
        try:
            norm = self.normalize(src)
        except Exception as e:
            self.log(f"skip {key}: {e}")
            return
        pos = sum(1 for s in self.stickers if s["pack_id"] == pack["id"])
        self.stickers.append(
            {
                "id": uuid7_at(CATALOG_TS, f"sticker:{pack['slug']}:{key}"),
                "pack_id": pack["id"],
                "position": pos,
                **meta,
                **norm,
            }
        )

    def parallel(self, jobs: list[Callable[[], Any]], workers: int = 6) -> list[Any]:
        with ThreadPoolExecutor(workers) as ex:
            return list(ex.map(lambda f: f(), jobs))

    # —— sources ——
    def noto(self) -> None:
        api = json.loads(_must(self.get(NOTO_API, self.raw / "noto" / "api.json")).read_text(encoding="utf8"))
        icons = sorted(api["icons"], key=lambda i: -int(i.get("popularity", 0)))
        by_cat: dict[str, list[dict[str, Any]]] = {}
        for ic in icons:
            by_cat.setdefault((ic.get("categories") or ["Symbols"])[0], []).append(ic)

        def noto_file(ic: dict[str, Any]) -> Path | None:
            cp = ic["codepoint"]
            dest = self.raw / "noto" / f"{cp}.webp"
            got = self.get(NOTO_FILE.format(cp=cp), dest)
            if got is None and "_fe0f" in cp:  # some variation-selector codepoints are published without it
                got = self.get(NOTO_FILE.format(cp=cp.replace("_fe0f", "")), dest)
            return got

        files = self.parallel([partial(noto_file, ic) for ic in icons], workers=8)
        path_of = {ic["codepoint"]: f for ic, f in zip(icons, files, strict=True)}
        for cat, items in by_cat.items():
            vi, slug = NOTO_CATEGORY_VI.get(cat, (cat, fold(cat).replace(" ", "-")))
            pack = self.add_pack(
                slug=f"noto-{slug}",
                name_en=f"Animated {cat}",
                name_vi=vi,
                source="NOTO",
                license="CC-BY-4.0",
                kind="EMOJI",
                category=slug,
                animated=True,
                attribution="Animated Noto Emoji by Google, CC BY 4.0",
                source_url="https://googlefonts.github.io/noto-emoji-animation/",
            )
            for ic in items:
                if path_of[ic["codepoint"]] is None:
                    self.log(f"noto {ic['codepoint']}: no animation published, skipped")
                    continue
                emoji = "".join(chr(int(c, 16)) for c in ic["codepoint"].split("_"))
                tags = [t.strip(":") for t in ic.get("tags", [])]
                name = tags[0].replace("-", " ").replace("_", " ") if tags else ic["name"]
                self.add_sticker(
                    pack,
                    ic["codepoint"],
                    path_of[ic["codepoint"]],
                    emoji=emoji,
                    name_en=name,
                    name_vi=name,
                    keywords=keywords(tags, name, cat, vi),
                )
            self.log(f"noto {cat}: {len(items)}")

    def inbt(self) -> None:
        tree = json.loads(_must(self.get(INBT_TREE, self.raw / "inbt" / "tree.json")).read_text(encoding="utf8"))
        for folder, (name_en, name_vi) in {
            "helen-inbt/com-texto": ("Helen INBT (captions)", "Helen INBT (có chữ)"),
            "helen-inbt/sem-texto": ("Helen INBT", "Helen INBT"),
        }.items():
            files = sorted(
                t["path"] for t in tree["tree"] if t["path"].startswith(folder + "/") and t["path"].endswith(".webp")
            )
            pack = self.add_pack(
                slug=fold(folder).replace("/", "-"),
                name_en=name_en,
                name_vi=name_vi,
                source="INBT",
                license="CC-BY-4.0",
                kind="STICKER",
                category="nhan-vat",
                animated=False,
                attribution="Helen INBT stickers by Sapiens Sintéticos (sapiensinteticos.com), CC BY 4.0",
                source_url="https://github.com/inhabitants/stickers",
            )
            local = self.parallel([partial(self.get, INBT_RAW.format(path=p), self.raw / "inbt" / p) for p in files])
            for p, f in zip(files, local, strict=True):
                slug = Path(p).stem.split("-", 1)[-1]
                self.add_sticker(
                    pack,
                    Path(p).stem,
                    f,
                    emoji=None,
                    name_en=slug.replace("-", " "),
                    name_vi=slug,
                    keywords=keywords(slug, "helen", "inbt"),
                )
            self.log(f"inbt {folder}: {len(files)}")

    def mssgs(self, api_key: str) -> None:
        h = {"X-API-Key": api_key}
        for slug in MSSGS_PACKS:
            meta_path = self.raw / "mssgs" / slug / "stickers.json"
            if not meta_path.exists():
                items: list[dict[str, Any]] = []
                offset = 0
                while True:
                    r = self.http.get(
                        f"{MSSGS_API}/stickers", params={"pack": slug, "limit": 200, "offset": offset}, headers=h
                    )
                    r.raise_for_status()
                    d = r.json()
                    items += d["stickers"]
                    offset += len(d["stickers"])
                    if not d["stickers"] or offset >= d.get("total", 0):
                        break
                    time.sleep(0.6)  # 120 calls/min per key
                meta_path.parent.mkdir(parents=True, exist_ok=True)
                meta_path.write_text(json.dumps(items, ensure_ascii=False), encoding="utf8")
            items = json.loads(meta_path.read_text(encoding="utf8"))
            vi, cat = MSSGS_VI[slug]
            pack = self.add_pack(
                slug=f"mssgs-{slug}",
                name_en=items[0].get("pack_name") or slug.replace("-", " ").title(),
                name_vi=vi,
                source="MSSGS",
                license="MSSGS-CREDIT",
                kind="STICKER",
                category=cat,
                animated=True,
                attribution="Stickers by mssgs-stickers.com",
                source_url=f"https://mssgs-stickers.com/packs/{slug}",
            )
            local = self.parallel(
                [
                    partial(self.get, it["animation"]["url"], self.raw / "mssgs" / slug / f"{it['id']}.apng")
                    for it in items
                ],
                workers=4,
            )
            for it, f in zip(items, local, strict=True):
                self.add_sticker(
                    pack,
                    it["id"],
                    f,
                    emoji=None,
                    name_en=it["name"],
                    name_vi=it["name"],
                    keywords=keywords(it.get("tags", []), it["name"], slug.split("-")),
                    credit=it.get("credit"),
                    source_page=it.get("page"),
                )
            self.log(f"mssgs {slug}: {len(items)}")

    def vietnamese(self) -> None:
        from PIL import Image, ImageDraw, ImageFont

        font_path = self.get(FONT_URL, self.raw / "fonts" / "BeVietnamPro-ExtraBold.ttf")
        pack = self.add_pack(
            slug="glitch-bieu-cam-viet",
            name_en="Vietnamese vibes",
            name_vi="Biểu cảm tiếng Việt",
            source="GLITCH",
            license="GLITCH-ORIGINAL",
            kind="STICKER",
            category="tieng-viet",
            animated=False,
            attribution="GLITCH original, CC BY 4.0; font Be Vietnam Pro (OFL 1.1)",
            source_url="https://github.com/google/fonts/tree/main/ofl/bevietnampro",
        )
        for i, (text, colour, en, kw) in enumerate(VN_EXPRESSIONS):
            out = self.raw / "glitch" / f"{i:02d}.png"
            if not out.exists():
                out.parent.mkdir(parents=True, exist_ok=True)
                size = 512
                img = Image.new("RGBA", (size, size), (0, 0, 0, 0))
                d = ImageDraw.Draw(img)
                words = text.split(" ")
                max_w = size - 2 * 34 - 60  # badge padding + margin for the tilt
                # Prefer one line; wrap at the middle word when it would get too small.
                lines = [text]
                fs = 112
                while fs > 64:
                    font = ImageFont.truetype(str(font_path), fs)
                    if max(d.textbbox((0, 0), ln, font=font)[2] for ln in lines) <= max_w:
                        break
                    if len(lines) == 1 and len(words) > 1 and fs <= 92:
                        half = (len(words) + 1) // 2
                        lines, fs = [" ".join(words[:half]), " ".join(words[half:])], 104
                        continue
                    fs -= 4
                font = ImageFont.truetype(str(font_path), fs)
                heights = [d.textbbox((0, 0), ln, font=font)[3] for ln in lines]
                y = (size - sum(heights) - 18 * (len(lines) - 1)) // 2
                # Rounded "badge" behind the words: the sticker shape.
                pad = 34
                widths = [d.textbbox((0, 0), ln, font=font)[2] for ln in lines]
                bw, bh = max(widths) + 2 * pad, sum(heights) + 18 * (len(lines) - 1) + 2 * pad
                bx, by = (size - bw) // 2, y - pad
                d.rounded_rectangle((bx + 10, by + 14, bx + bw + 10, by + bh + 14), radius=48, fill=(0, 0, 0, 90))
                d.rounded_rectangle((bx, by, bx + bw, by + bh), radius=48, fill=colour, outline="white", width=12)
                for ln, hgt, w in zip(lines, heights, widths, strict=True):
                    d.text(
                        ((size - w) // 2, y), ln, font=font, fill="white", stroke_width=6, stroke_fill=(0, 0, 0, 160)
                    )
                    y += hgt + 18
                img = img.rotate((-4, 3, -2, 5)[i % 4], resample=Image.Resampling.BICUBIC, expand=False)
                img.save(out)
            self.add_sticker(
                pack, f"vn-{i:02d}", out, emoji=None, name_en=en, name_vi=text, keywords=keywords(text, en, kw)
            )
        self.log(f"glitch vietnamese: {len(VN_EXPRESSIONS)}")

    def finish(self) -> dict[str, Any]:
        for p in self.packs:
            mine = [s for s in self.stickers if s["pack_id"] == p["id"]]
            p["sticker_count"] = len(mine)
            p["tray_sticker_id"] = mine[0]["id"] if mine else None
        catalog = {"generated_at": datetime.now(UTC).isoformat(), "packs": self.packs, "stickers": self.stickers}
        (self.root / "catalog.json").write_text(json.dumps(catalog, ensure_ascii=False, indent=1), encoding="utf8")
        return {
            "packs": len(self.packs),
            "stickers": len(self.stickers),
            "by_source": {
                src: sum(1 for p in self.packs if p["source"] == src) for src in ("NOTO", "INBT", "MSSGS", "GLITCH")
            },
            "assets_mb": round(sum(f.stat().st_size for f in self.assets.glob("*.webp")) / 1e6, 1),
            "thumbs_mb": round(sum(f.stat().st_size for f in self.thumbs.glob("*.webp")) / 1e6, 1),
        }


def shrink(root: Path, log: Callable[[str], None]) -> dict[str, Any]:
    """Bring every catalog asset under MAX_BYTES without re-downloading."""
    b = Builder(root, log)
    cat = json.loads((root / "catalog.json").read_text(encoding="utf8"))
    b.packs, b.stickers = cat["packs"], cat["stickers"]
    n = b.shrink_oversized()
    log(f"shrunk {n} oversized stickers")
    return {"shrunk": n, **b.finish()}


def fetch(root: Path, log: Callable[[str], None], sources: list[str]) -> dict[str, Any]:
    b = Builder(root, log)
    if "vietnamese" in sources:
        b.vietnamese()
    if "noto" in sources:
        b.noto()
    if "inbt" in sources:
        b.inbt()
    if "mssgs" in sources:
        key = os.environ.get("MSSGS_API_KEY", "").strip()
        if not key:
            raise SystemExit("MSSGS_API_KEY is not set (the key is read from the environment only)")
        b.mssgs(key)
    return b.finish()


def load(t: Any, root: Path) -> dict[str, int]:
    """Upsert the catalog metadata into the local DB (idempotent; files go to S3 separately).

    One JSON document is COPYed into a temp table and expanded server-side, so
    thousands of rows load in one round trip and re-runs update in place.
    """
    catalog = json.loads((root / "catalog.json").read_text(encoding="utf8"))
    doc = json.dumps({"packs": catalog["packs"], "stickers": catalog["stickers"]}, ensure_ascii=False)
    # json.dumps already escapes control characters; COPY text format only needs backslashes doubled.
    doc = doc.replace("\\", "\\\\")
    end_of_copy = "\\."
    sql = f"""BEGIN;
CREATE TEMP TABLE ws_catalog (doc jsonb);
COPY ws_catalog FROM STDIN;
{doc}
{end_of_copy}
INSERT INTO messaging.sticker_packs (id, slug, name_en, name_vi, kind, category, source, license, attribution,
    source_url, animated, position, sticker_count, state)
SELECT (p->>'id')::uuid, p->>'slug', p->>'name_en', p->>'name_vi', p->>'kind', p->>'category', p->>'source',
       p->>'license', p->>'attribution', p->>'source_url', (p->>'animated')::boolean, (p->>'position')::int,
       (p->>'sticker_count')::int, 'ACTIVE'
FROM ws_catalog, jsonb_array_elements(doc->'packs') p
ON CONFLICT (id) DO UPDATE SET name_en = EXCLUDED.name_en, name_vi = EXCLUDED.name_vi, attribution = EXCLUDED.attribution,
    source_url = EXCLUDED.source_url, position = EXCLUDED.position, sticker_count = EXCLUDED.sticker_count,
    updated_at = now(), version = messaging.sticker_packs.version + 1;
INSERT INTO messaging.stickers (id, pack_id, position, emoji, name_en, name_vi, keywords, format, content_type, animated,
    width, height, size_bytes, object_key, thumb_object_key, sha256)
SELECT (s->>'id')::uuid, (s->>'pack_id')::uuid, (s->>'position')::int, s->>'emoji', s->>'name_en', s->>'name_vi',
       ARRAY(SELECT jsonb_array_elements_text(s->'keywords')), s->>'format', s->>'content_type', (s->>'animated')::boolean,
       (s->>'width')::int, (s->>'height')::int, (s->>'size_bytes')::int, s->>'object_key', s->>'thumb_object_key',
       decode(s->>'sha256', 'hex')
FROM ws_catalog, jsonb_array_elements(doc->'stickers') s
ON CONFLICT (id) DO UPDATE SET name_en = EXCLUDED.name_en, name_vi = EXCLUDED.name_vi, keywords = EXCLUDED.keywords,
    object_key = EXCLUDED.object_key, thumb_object_key = EXCLUDED.thumb_object_key, sha256 = EXCLUDED.sha256,
    size_bytes = EXCLUDED.size_bytes, width = EXCLUDED.width, height = EXCLUDED.height, animated = EXCLUDED.animated,
    updated_at = now();
UPDATE messaging.sticker_packs p SET tray_sticker_id = (c->>'tray_sticker_id')::uuid
FROM ws_catalog, jsonb_array_elements(doc->'packs') c
WHERE p.id = (c->>'id')::uuid AND c->>'tray_sticker_id' IS NOT NULL;
COMMIT;
"""
    t.script(iter([sql.encode("utf8")]))
    rows = t.query("select (select count(*) from messaging.sticker_packs), (select count(*) from messaging.stickers)")[
        0
    ]
    return {"packs": int(rows[0]), "stickers": int(rows[1])}


# —— conversation stickers (WorldSeed) ——
# Folded cue → catalog keywords. A sticker answers the mood of the message it follows.
MOODS: list[tuple[tuple[str, ...], tuple[str, ...]]] = [
    (("haha", "hihi", "=))", ":))", "cuoi", "lol", "xiu", "lmao", "hehe"), ("laugh", "cuoi", "lol", "haha")),
    (("cam on", "thanks", "thank", "tks", "camon"), ("thanks", "cam on")),
    (("yeu", "thuong", "love", "<3", "❤"), ("love", "yeu", "heart", "thuong")),
    (("buon", "khoc", "sad", "cry", "huhu", "tiec"), ("cry", "sad", "khoc", "buon")),
    (("ok", "oke", "duoc", "dong y", "chuan", "dung roi", "agree", "yes"), ("ok", "chuan", "yes", "agree")),
    (("wow", "ua", "troi", "omg", "that ha", "really", "what"), ("wow", "surprise", "shock", "ua")),
    (("chao", "hello", "hi ", "bye", "tam biet", "hey"), ("hello", "wave", "bye", "chao")),
    (("an ", "doi", "com", "bun", "pho", "tra sua", "food", "eat", "lunch"), ("food", "eat", "hungry", "an")),
    (("ngu", "good night", "met", "tired", "sleep"), ("sleep", "ngu ngon", "tired", "met")),
    (("xin loi", "sorry"), ("sorry", "xin loi")),
    (("co len", "fighting", "gogo", "let's go"), ("co len", "let's go", "fighting")),
]
FALLBACK_MOOD = ("ok", "laugh", "chuan", "haha")


class StickerIndex:
    """Folded keyword -> sticker ids, built from catalog.json (STICKER packs first)."""

    def __init__(self, catalog: dict[str, Any]) -> None:
        kind = {p["id"]: p["kind"] for p in catalog["packs"]}
        self.by_kw: dict[str, list[str]] = {}
        for s in catalog["stickers"]:
            for k in s.get("keywords", []):
                lst = self.by_kw.setdefault(k, [])
                # Character stickers read better in chat than bare emoji: put them first.
                if kind.get(s["pack_id"]) == "STICKER":
                    lst.insert(0, s["id"])
                else:
                    lst.append(s["id"])

    @classmethod
    def load(cls, root: Path) -> StickerIndex | None:
        f = root / "catalog.json"
        return cls(json.loads(f.read_text(encoding="utf8"))) if f.exists() else None

    def pick(self, text: str, r: Any) -> str | None:
        t = " " + fold(text) + " "
        keys = next((kws for cues, kws in MOODS if any(c in t for c in cues)), FALLBACK_MOOD)
        pool = [sid for k in keys for sid in self.by_kw.get(k, [])[:60]]
        return r.choice(pool) if pool else None


SEED_TAIL_SQL = r"""
WITH last AS (
    SELECT DISTINCT ON (m.channel_id) m.channel_id, m.community_id, m.channel_seq, m.author_user_id,
           replace(replace(coalesce(m.body_text, ''), E'\t', ' '), E'\n', ' ') AS body, m.created_at
    FROM messaging.messages m
    WHERE m.community_id = ANY('{COMMUNITIES}'::uuid[])
      AND m.status = 'ACTIVE' AND m.thread_root_message_id IS NULL
    ORDER BY m.channel_id, m.channel_seq DESC
), prev AS (
    SELECT DISTINCT ON (l.channel_id) l.channel_id, p.author_user_id AS responder
    FROM last l
    JOIN messaging.messages p ON p.channel_id = l.channel_id AND p.channel_seq < l.channel_seq
     AND p.channel_seq >= l.channel_seq - 20 AND p.author_user_id <> l.author_user_id AND p.status = 'ACTIVE'
    ORDER BY l.channel_id, p.channel_seq DESC
)
SELECT l.channel_id, l.community_id, s.last_seq, p.responder, l.body,
       to_char(l.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
FROM last l JOIN prev p USING (channel_id)
JOIN messaging.channel_sequences s ON s.channel_id = l.channel_id
WHERE s.last_seq = l.channel_seq
"""

SEED_INSERT_SQL = """
WITH ins AS (
  INSERT INTO messaging.messages (id, community_id, channel_id, channel_seq, author_user_id, client_message_id, body_text,
      body_format, kind, status, attachments_count, created_at, updated_at, sticker_id)
  SELECT w.id, w.community_id, w.channel_id, w.seq, w.author, w.id, '', 'PLAIN', 'USER', 'ACTIVE', 0, w.at, w.at, w.sticker
  FROM ws_st w JOIN messaging.channel_sequences s ON s.channel_id = w.channel_id AND s.last_seq = w.seq - 1
  ON CONFLICT DO NOTHING
  RETURNING id, channel_id, channel_seq, author_user_id, sticker_id, created_at
), seq AS (
  UPDATE messaging.channel_sequences s SET last_seq = i.channel_seq, updated_at_source = i.created_at, updated_at = now(),
      version = s.version + 1
  FROM ins i WHERE s.channel_id = i.channel_id
  RETURNING 1
), ch AS (
  UPDATE community.channels c SET message_count = c.message_count + 1, last_message_id = i.id
  FROM ins i WHERE c.id = i.channel_id
  RETURNING 1
), rec AS (
  INSERT INTO messaging.sticker_recents (user_id, sticker_id, used_at)
  SELECT author_user_id, sticker_id, created_at FROM ins
  ON CONFLICT (user_id, sticker_id) DO UPDATE SET used_at = greatest(messaging.sticker_recents.used_at, EXCLUDED.used_at)
  RETURNING 1
)
SELECT (SELECT count(*) FROM ins), (SELECT count(*) FROM seq), (SELECT count(*) FROM ch), (SELECT count(*) FROM rec);
"""


def seed_messages(t: Any, root: Path, profile_out: Path, share: float = 0.35, seed: int = 20261127) -> dict[str, int]:
    """Append sticker replies to the end of seed channels already loaded locally.

    Only new rows at the channel tail (seq = last_seq + 1, a few seconds to
    minutes after the last message, by a member who just spoke there), so
    nothing already loaded is rewritten. Deterministic and idempotent: rows use
    fixed ids, and a channel whose tail moved is skipped by the seq guard.
    """
    import random

    idx = StickerIndex.load(root)
    if idx is None:
        raise SystemExit("catalog.json not found: run `worldseed stickers fetch` first")
    # Seed communities of this profile (ids from its manifest), so real users' spaces are never touched.
    import uuid as _uuid

    from .shards import read_rows

    # str(UUID(...)) rejects anything that is not a UUID before it reaches the SQL literal.
    communities = [
        str(_uuid.UUID(c["id"])) for c in read_rows(profile_out / "operational" / "community", "communities")
    ]
    if not communities:
        raise SystemExit(f"no materialized communities under {profile_out}")
    query = SEED_TAIL_SQL.replace("{COMMUNITIES}", "{" + ",".join(communities) + "}")
    plan = []
    for channel_id, community_id, last_seq, responder, body, at in t.query(query):
        r = random.Random(f"{seed}:{channel_id}")
        if r.random() > share:
            continue
        sid = idx.pick(body, r)
        if not sid:
            continue
        ts = datetime.fromisoformat(at.replace("Z", "+00:00")) + timedelta(seconds=r.randint(4, 240))
        mid = uuid7_at(ts, f"sticker-msg:{channel_id}:{last_seq}")
        plan.append((mid, community_id, channel_id, int(last_seq) + 1, responder, sid, ts.isoformat()))
    if not plan:
        return {"planned": 0}
    vals = ",\n".join(
        f"('{m}'::uuid, '{c}'::uuid, '{ch}'::uuid, {seq}, '{a}'::uuid, '{s}'::uuid, '{ts}'::timestamptz)"
        for m, c, ch, seq, a, s, ts in plan
    )
    sql = (
        "BEGIN;\nCREATE TEMP TABLE ws_st (id uuid, community_id uuid, channel_id uuid, seq bigint, author uuid,"
        " sticker uuid, at timestamptz);\n"
        f"INSERT INTO ws_st VALUES {vals};\n{SEED_INSERT_SQL}COMMIT;\n"
    )
    t.script(iter([sql.encode("utf8")]))
    n = t.query("select count(*) from messaging.messages where sticker_id is not null")[0][0]
    return {"planned": len(plan), "sticker_messages_total": int(n)}
