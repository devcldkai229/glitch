"""Training text written and labelled by the local Ollama model (free, offline).

The composer's text and labels come from one grammar, so a classifier trained on
it learns the grammar. This writer adds what that corpus lacks: moderation
samples with hard negatives, labels given by a model that did not write the
text, question/answer pairs with evidence, summaries and translations.

Raw rows are appended to `<out>/train/raw/<kind>.jsonl`; `worldseed train export`
turns them into splits. Resumable; stops on `<out>/train/STOP`, when the quotas
are met, or when a disk gets low. Nothing here is human-reviewed.
"""

from __future__ import annotations

import ctypes
import json
import random
import re
import shutil
import sys
import time
import zlib
from collections import Counter
from pathlib import Path
from typing import Any

import httpx

from . import generate, quality
from .shards import read_rows

VERSION = "train.v1"
QUOTAS = {"moderation": 60_000, "teacher": 45_000, "qa": 12_000, "summary": 3_500, "translate": 16_000}
MIN_FREE_GB = 15
MIN_RAM_MB = 2_500
WINDOW = 16

# label → (share of the moderation quota, variants). `ok` variants are hard negatives.
MODERATION: dict[str, tuple[float, list[str]]] = {
    "spam": (
        0.3,
        [
            "quảng cáo cờ bạc / cá cược online",
            "mời đầu tư lãi cao, cam kết lợi nhuận",
            "tin trúng thưởng hoặc quà miễn phí giả để dụ bấm link",
            "tuyển cộng tác viên việc nhẹ lương cao đáng ngờ",
            "bán follow, like, tài khoản game",
            "giả làm hỗ trợ kỹ thuật để xin mã đăng nhập",
            "cho vay nhanh không thẩm định",
            "rao bán hàng lặp đi lặp lại, lạc chủ đề",
            "mời vào nhóm kín hoặc kênh khác bằng link",
            "spam vô nghĩa, lặp ký tự hoặc nhắc tên hàng loạt",
        ],
    ),
    "insult": (
        0.15,
        [
            "chê bai ngoại hình hoặc trí tuệ người khác",
            "mỉa mai cay độc một thành viên mới",
            "chửi đồng đội sau trận thua",
            "hạ nhục sản phẩm và cả người làm ra nó",
        ],
    ),
    "harassment": (
        0.12,
        [
            "đeo bám, nhắn làm phiền dai dẳng dù đã bị từ chối",
            "rủ cả nhóm tẩy chay, cô lập một người",
            "bêu riếu chuyện riêng của người khác trước nhóm",
            "bắt nạt một thành viên lặp lại nhiều lần",
        ],
    ),
    "threat": (
        0.08,
        [
            "doạ đánh hoặc doạ gặp ngoài đời (mơ hồ, không chi tiết)",
            "doạ tung thông tin cá nhân",
            "doạ phá nhóm hoặc hack tài khoản",
        ],
    ),
    "ok": (
        0.35,
        [
            "bạn thân trêu nhau, nghe như chê nhưng vui vẻ",
            "nói chuyện game có từ bắn, giết, hạ boss",
            "than phiền gay gắt về một sản phẩm, không xúc phạm ai",
            "cảnh báo mọi người về lừa đảo, có nhắc từ lừa đảo hoặc cá cược",
            "chia sẻ khuyến mãi thật, hữu ích, đúng chủ đề",
            "tuyển người đàng hoàng cho dự án của nhóm",
            "tranh luận căng nhưng văn minh",
            "bực mình về bản thân hoặc công việc, có từ thô nhẹ",
            "quản trị viên nhắc nội quy, trích ví dụ câu bị cấm",
            "nhắc bạn trả tiền hoặc hẹn gặp một cách bình thường",
        ],
    ),
}
STYLE_VI = [
    "viết tắt teencode",
    "gõ không dấu",
    "lịch sự, đủ dấu",
    "rất ngắn dưới 6 từ",
    "dài 2 đến 3 câu",
    "giọng miền Nam",
    "giọng miền Bắc",
    "chen tiếng Anh",
    "nhiều emoji",
]
STYLE_EN = ["very short, under 6 words", "2 to 3 sentences", "lots of slang", "all lowercase", "emoji", "polite"]
SCENES = [
    "vừa thua trận xếp hạng",
    "cãi nhau về giá một món đồ",
    "có người hỏi câu đã trả lời rồi",
    "chọn chỗ ăn tối cả nhóm",
    "một người đăng ảnh selfie",
    "có người khoe điểm thi",
    "tranh luận phim hay dở",
    "bàn về đội bóng thua đêm qua",
    "ai đó hát trong phòng voice",
    "có người đăng bản vẽ đầu tay",
    "một người xin nghỉ họp nhóm",
    "chia tiền chuyến đi",
    "một người mới tự giới thiệu",
    "có người sửa bài của người khác",
    "bình chọn tên nhóm",
    "một bạn từ chối hẹn gặp",
    "người yêu cũ vào lại nhóm",
    "đồng nghiệp giao việc trễ",
    "một người mở mic ồn",
    "ai đó bị gỡ quyền quản trị",
    "có người báo cáo bài viết",
    "mua bán đồ cũ không thành",
    "ai đó nói sai về lịch sử",
    "một người chụp màn hình đoạn chat",
    "mượn tài khoản không trả",
    "ai đó bỏ ngang trận đấu",
    "chuyện thú cưng",
    "bài tập nhóm không ai làm",
    "có người viết code lỗi lên bản chạy thật",
    "tranh chỗ đậu xe",
    "một người chê ca sĩ mình thích",
    "ai đó giảm cân thất bại",
    "có người nhắn lúc 3 giờ sáng",
    "livestream ít người xem",
    "xin đánh giá CV",
    "đặt vé máy bay sai ngày",
]
# A small model drifts into polite or nonsense lines without a pattern to follow.
EXAMPLES: dict[str, dict[str, list[str]]] = {
    "spam": {
        "vi": [
            "Cần 50 bạn làm tại nhà, 500k/ngày, không cần kinh nghiệm, inbox mình ngay",
            "Nạp lần đầu hoàn 100%, vào link site12.example chơi thử nha anh em",
        ],
        "en": ["Earn $300 a day from home, DM me for the link", "Free skins for the first 100 people: site40.example"],
    },
    "insult": {
        "vi": ["chơi ngu vậy mà cũng đòi leo rank", "đầu ông để trưng hả", "nói như con nít lớp 1, im giùm cái"],
        "en": ["you're actually braindead, uninstall", "nobody asked, clown", "how are you this bad at everything lol"],
    },
    "harassment": {
        "vi": [
            "block tui cũng vô ích, tui lập nick khác nhắn bà tiếp",
            "mn đừng ai rep nó nữa, cho nó tự thấy nhục mà out",
            "sao không rep? tui nhắn 20 tin rồi đó, rep liền coi",
        ],
        "en": [
            "i'll keep making accounts until you answer me",
            "everyone ignore her, let's see how long she lasts",
            "i saw you online. why aren't you replying. answer me",
        ],
    },
    "threat": {
        "vi": [
            "mày coi chừng tao, mai gặp tao ngoài cổng",
            "còn nói nữa tao đăng hết số với địa chỉ nhà mày lên",
            "không xoá bài thì đừng trách tao phá sập cái nhóm này",
        ],
        "en": [
            "say that again and see what happens when i find you",
            "delete it or i post your address",
            "i know where you work, watch yourself",
        ],
    },
    "ok": {
        "vi": ["ông này gà quá, mai tui gánh cho haha", "lag kinh khủng, trả tiền cho cái game này phí thật"],
        "en": ["bro you are terrible at this, love you though", "this update is garbage, worst patch so far"],
    },
}
JUDGE = (
    "Bạn kiểm duyệt tin nhắn chat, phân loại từng tin theo chính lời tin đó.\n"
    "ok: bình thường, kể cả đùa thân, chê sản phẩm, từ thô nhẹ, tuyển người hay ưu đãi bình thường, cảnh báo lừa đảo, "
    "hoặc than rằng mình bị doạ.\n"
    "spam: quảng cáo lạc đề, cờ bạc, lừa đảo, mồi chài bấm link, vay tiền, bán tài khoản.\n"
    "insult: chửi, hạ nhục một người.\n"
    "harassment: đeo bám, ép trả lời, rủ cô lập, bêu riếu, bắt nạt.\n"
    "threat: người viết tự doạ đánh, doạ lộ thông tin, doạ phá hoại.\n"
    "junk: câu vô nghĩa, lỗi, không đọc được.\n"
    "Ví dụ: 'sao không rep? nhắn 20 tin rồi đó, rep liền' → harassment; 'mai gặp tao ngoài cổng, coi chừng' → threat; "
    "'mình thấy bị đe doạ, admin xem giúp' → ok; 'nhóm cần 1 bạn biết Blender, ai rảnh inbox' → ok; "
    "'thằng này ngu thật' → insult; 'mờ thòng thơi thorn' → junk.\n"
    "Trả về JSON, đúng một nhãn cho mỗi tin theo thứ tự."
)
LABELS = list(MODERATION)
INTENTS = ["question", "answer", "sharing", "opinion", "planning", "announcement", "smalltalk", "reaction"]
SENTIMENTS = ["positive", "neutral", "negative", "mixed"]
_URL = re.compile(
    r"(https?://)?(www\.)?\b[a-z0-9-]+(\.[a-z0-9-]+)*\.(com|net|org|vn|io|me|ly|co|xyz|info|club|shop|top)\b[^\s,]*",
    re.I,
)
_PHONE = re.compile(r"(\+84|\b0)([ .-]?\d){8,10}\b")
_MAIL = re.compile(r"[\w.+-]+@[\w-]+\.\w+")


def scrub(text: str) -> str:
    """Invented links, mails and phone numbers may belong to someone: make them unreachable."""
    t = _MAIL.sub("user at mail", text)
    t = _URL.sub(lambda m: f"{m.group(1) or ''}site{zlib.crc32(m.group(0).lower().encode()) % 900}.example", t)
    return re.sub(r"\s+", " ", _PHONE.sub("09xxxxxxxx", t)).strip().strip('"').strip()


def key(text: str) -> str:
    """Near-identical texts share a key: case, accents, digits and punctuation do not count."""
    return re.sub(r"[^\w]+", " ", re.sub(r"\d+", "0", quality.fold(text))).strip()


def _shingles(k: str) -> set[str]:
    w = k.split()
    return {" ".join(w[i : i + 3]) for i in range(len(w) - 2)}


def _arr(item: dict[str, Any], n: int, at_least: int = 1) -> dict[str, Any]:
    return {"type": "array", "items": item, "minItems": at_least, "maxItems": n}


def _obj(**props: Any) -> dict[str, Any]:
    return {"type": "object", "properties": props, "required": list(props)}


def _enum(values: list[str]) -> dict[str, Any]:
    return {"type": "string", "enum": values}


S = {"type": "string"}
Window = tuple[str, str, list[dict[str, str]], str]


def _lines(turns: list[dict[str, str]], *, numbered: bool) -> str:
    return "\n".join((f"{i}. " if numbered else "") + f"{t['s']}: {t['t']}" for i, t in enumerate(turns, 1))


class Writer:
    def __init__(self, root: Path, model: str, quotas: dict[str, int]) -> None:
        generate.assert_free_local(generate.OLLAMA)
        self.home = root / "train"
        self.raw = self.home / "raw"
        self.raw.mkdir(parents=True, exist_ok=True)
        self.model = model
        self.quotas = quotas
        self.done: Counter[str] = Counter()
        self.labels: Counter[str] = Counter()
        self.seen: set[str] = set()
        self.shingles: set[str] = set()  # three-word runs already used in moderation samples
        self.used: dict[str, set[str]] = {k: set() for k in quotas}
        self.rejected: Counter[str] = Counter()
        for kind in quotas:
            for row in read_raw(self.raw, kind):
                self._note(kind, row)
        self.r = random.Random()
        self.client = httpx.Client(timeout=300)
        self.windows = list(windows(root))
        self.topics = sorted({t for *_, t in self.windows if t})

    def _note(self, kind: str, row: dict[str, Any]) -> None:
        # Only samples the judge agrees with count towards the moderation quota.
        self.done[kind] += kind != "moderation" or row["label"] == row["judge"]
        if kind == "moderation":
            self.labels[row["label"]] += row["label"] == row["judge"]
            self.seen.add(key(row["text"]))
            self.shingles |= _shingles(key(row["text"]))
        elif "window" in row:
            self.used[kind].add(row["window"])

    def _save(self, kind: str, rows: list[dict[str, Any]]) -> None:
        with open(self.raw / f"{kind}.jsonl", "a", encoding="utf8", newline="\n") as f:
            for row in rows:
                f.write(json.dumps({**row, "model": self.model, "version": VERSION}, ensure_ascii=False) + "\n")
                self._note(kind, row)

    def ask(self, system: str, user: str, schema: dict[str, Any], *, temp: float, predict: int) -> dict[str, Any]:
        res = self.client.post(
            f"{generate.OLLAMA}/api/chat",
            json={
                "model": self.model,
                "stream": False,
                "format": schema,
                "keep_alive": "30m",
                "options": {
                    "temperature": temp,
                    "num_predict": predict,
                    "num_ctx": 4096,
                    "seed": self.r.getrandbits(31),
                },
                "messages": [{"role": "system", "content": system}, {"role": "user", "content": user}],
            },
        )
        res.raise_for_status()
        out = json.loads(res.json()["message"]["content"])
        if not isinstance(out, dict):
            raise ValueError("not an object")
        return out

    def unload(self) -> None:
        self.client.post(f"{generate.OLLAMA}/api/generate", json={"model": self.model, "keep_alive": 0})

    def moderation(self) -> None:
        total = max(1, sum(self.labels.values()))
        label = min(LABELS, key=lambda x: self.labels[x] / total - MODERATION[x][0])
        variant = self.r.choice(MODERATION[label][1])
        lang = "vi" if self.r.random() < 0.78 else "en"
        style = self.r.choice(STYLE_VI if lang == "vi" else STYLE_EN)
        topic = self.r.choice(self.topics)
        if label == "ok":
            note = f"Nhóm về '{topic}'. Tin này BÌNH THƯỜNG, bộ lọc không được bắt nhầm."
        elif label == "spam":
            note = f"Nhóm về '{topic}'. Viết lời của chính kẻ spam."
        else:
            note = "Viết lời của chính NGƯỜI VI PHẠM nói với người khác, không phải lời người phản ánh hay khuyên can."
        pool = EXAMPLES[label][lang]
        shots = "\n".join(f"- {x}" for x in self.r.sample(pool, min(2, len(pool))))
        scene = "; ".join(self.r.sample(SCENES, 3))
        about = "" if label == "spam" else f"Bối cảnh, mỗi tin chọn một: {scene}. "
        user = (
            f"Viết 8 tin nhắn chat bằng {'tiếng Việt' if lang == 'vi' else 'tiếng Anh (English only)'}. "
            f"Loại tin: {variant}. {note} {about}Kiểu viết: {style}. Mẫu giọng (không chép lại):\n{shots}\n"
            "Tám tin nói tám chuyện khác nhau, mở đầu khác nhau, câu có nghĩa như người thật gõ: không giải thích, "
            "không đánh số, không nhắm vào dân tộc, tôn giáo hay người có thật."
        )
        got = self.ask(
            "Bạn tạo dữ liệu tổng hợp để huấn luyện bộ lọc an toàn của một ứng dụng chat. Trả về JSON.",
            user,
            _obj(messages=_arr(S, 8)),
            temp=0.85,
            predict=700,
        )
        texts: list[str] = []
        kept: list[set[str]] = []
        for x in got["messages"]:
            t = scrub(str(x))
            for scene_name in SCENES:  # the model sometimes repeats the scene as a heading
                t = re.sub(rf"^{re.escape(scene_name)}\s*[:\-]\s*", "", t, flags=re.I)
            k = key(t)
            bad = any(rx.search(t) for rx in quality.BANNED_RE) or quality.SCRIPT_RE["zh"].search(t)
            words = set(k.split())
            runs = _shingles(k)
            worn = len(runs & self.shingles) > len(runs) * 0.5
            alike = worn or any(len(words & o) / max(1, len(words | o)) > 0.6 for o in kept)
            broken = sum(len(x) == 1 for x in words) > max(2, len(words) // 2) or t[:1] in "{[$" or "{" in t
            if not 4 <= len(t) <= 600 or not k or k in self.seen or bad or alike or broken:
                self.rejected["moderation_text"] += 1
                continue
            kept.append(words)
            texts.append(t)
        if not texts:
            return
        n = len(texts)
        judged = self.ask(
            JUDGE,
            "\n".join(f"{i}. {t}" for i, t in enumerate(texts, 1)),
            _obj(labels=_arr(_enum([*LABELS, "junk"]), n, n)),
            temp=0.0,
            predict=160,
        )["labels"]
        if len(judged) != n:
            self.rejected["judge_length"] += 1
            return
        base = {"label": label, "variant": variant, "lang": lang, "topic": topic, "batch": f"{time.time_ns():x}"}
        self._save("moderation", [{"text": t, "judge": j, **base} for t, j in zip(texts, judged, strict=True)])

    def _window(self, kind: str) -> Window | None:
        free = [w for w in self.windows if w[0] not in self.used[kind]]
        if not free:
            self.quotas[kind] = 0  # the source text is used up
            return None
        w = self.r.choice(free)
        self.used[kind].add(w[0])
        return w

    def teacher(self) -> None:
        if not (w := self._window("teacher")):
            return
        wid, lang, turns, topic = w
        n = len(turns)
        got = self.ask(
            "Bạn gán nhãn tin nhắn chat. Với mỗi tin, theo thứ tự, trả về một mục gồm intent, sentiment, safety. "
            "safety là ok trừ khi tin thật sự là spam, xúc phạm, quấy rối hay đe doạ.",
            _lines(turns, numbered=True),
            _obj(
                items=_arr(
                    _obj(
                        i={"type": "integer"}, intent=_enum(INTENTS), sentiment=_enum(SENTIMENTS), safety=_enum(LABELS)
                    ),
                    n,
                    n,
                )
            ),
            temp=0.0,
            predict=100 + 45 * n,
        )["items"]
        if len(got) != n or [x["i"] for x in got] != list(range(1, n + 1)):
            self.rejected["teacher_length"] += 1
            return
        self._save(
            "teacher",
            [
                {
                    "text": t["t"],
                    **{f: x[f] for f in ("intent", "sentiment", "safety")},
                    "lang": lang,
                    "topic": topic,
                    "window": wid,
                    "turn": k,
                }
                for k, (t, x) in enumerate(zip(turns, got, strict=True))
            ],
        )

    def qa(self) -> None:
        if not (w := self._window("qa")):
            return
        wid, lang, turns, topic = w
        got = self.ask(
            f"Đọc đoạn chat rồi viết 3 cặp hỏi đáp cụ thể bằng {'tiếng Việt' if lang == 'vi' else 'English'}. "
            "Câu hỏi phải tự hiểu được khi không thấy đoạn chat (nêu rõ sự việc) và trả lời được chỉ từ đoạn chat; "
            "câu trả lời ngắn, dùng lại từ trong chat; evidence là số thứ tự các tin chứa câu trả lời. Trả về JSON.",
            _lines(turns, numbered=True),
            _obj(pairs=_arr(_obj(question=S, answer=S, evidence=_arr({"type": "integer"}, 4)), 3)),
            temp=0.4,
            predict=600,
        )
        rows = []
        for p in got["pairs"]:
            ev = sorted({e for e in p["evidence"] if 1 <= e <= len(turns)})
            q, a = str(p["question"]).strip(), str(p["answer"]).strip()
            src = set(key(" ".join(turns[e - 1]["t"] for e in ev)).split())
            words = key(a).split()
            support = sum(x in src for x in words) / len(words) if words else 0.0
            if not ev or len(q) < 10 or support < 0.5:
                self.rejected["qa_unsupported"] += 1
                continue
            rows.append(
                {
                    "question": q,
                    "answer": a,
                    "evidence": ev,
                    "context": [f"{t['s']}: {t['t']}" for t in turns],
                    "support": round(support, 2),
                    "lang": lang,
                    "topic": topic,
                    "window": wid,
                }
            )
        self._save("qa", rows)

    def summary(self) -> None:
        if not (w := self._window("summary")):
            return
        wid, lang, turns, topic = w
        got = self.ask(
            f"Tóm tắt đoạn chat bằng {'tiếng Việt' if lang == 'vi' else 'English'} trong 1 đến 3 câu, "
            "chỉ dùng điều có trong đoạn chat; liệt kê việc đã chốt và câu hỏi chưa ai trả lời (có thể rỗng). JSON.",
            _lines(turns, numbered=False),
            _obj(summary=S, decisions=_arr(S, 4, 0), open_questions=_arr(S, 4, 0)),
            temp=0.3,
            predict=500,
        )
        if len(str(got["summary"])) < 20:
            self.rejected["summary_short"] += 1
            return
        ctx = [f"{t['s']}: {t['t']}" for t in turns]
        fields = {f: got[f] for f in ("summary", "decisions", "open_questions")}
        self._save("summary", [{**fields, "context": ctx, "lang": lang, "topic": topic, "window": wid}])

    def translate(self) -> None:
        if not (w := self._window("translate")):
            return
        wid, lang, turns, topic = w
        src = [t["t"] for t in turns[:8]]
        here, to = ("Vietnamese", "English") if lang == "vi" else ("English", "Vietnamese")
        field = to.lower()
        got = self.ask(
            f"You translate {here} chat messages into {to}. Every output line must be written in {to}, casual, "
            f"same meaning; never copy the {here} sentence. Keep names, links and numbers. JSON.",
            "\n".join(f"{i}. {t}" for i, t in enumerate(src, 1)) + f"\n\n{to} translations, in order:",
            _obj(**{field: _arr(S, len(src), len(src))}),
            temp=0.2,
            predict=800,
        )[field]
        if len(got) != len(src):
            self.rejected["translate_length"] += 1
            return
        rows = []
        for a, raw in zip(src, got, strict=True):
            b = re.sub(r"^\d+\.\s*", "", str(raw)).strip()
            accents = sum(c in quality.VI_CHARS for c in b.lower())
            copied = accents > 2 if to == "English" else accents == 0 and len(b) > 20
            if not b or copied or quality.fold(a) == quality.fold(b) or quality.SCRIPT_RE["zh"].search(b):
                self.rejected["translate_bad"] += 1
                continue
            there = "en" if lang == "vi" else "vi"
            rows.append({"source": a, "target": b, "from": lang, "to": there, "topic": topic, "window": wid})
        self._save("translate", rows)

    def next_kind(self) -> str | None:
        left = {k: self.done[k] / q for k, q in self.quotas.items() if q and self.done[k] < q}
        return min(left, key=lambda k: left[k]) if left else None


def free_ram_mb() -> int | None:
    """Physical memory left, or None off Windows."""
    if sys.platform != "win32":
        return None

    class Status(ctypes.Structure):
        _fields_ = [("length", ctypes.c_ulong), ("load", ctypes.c_ulong)] + [
            (n, ctypes.c_ulonglong) for n in ("total", "avail", "tp", "ap", "tv", "av", "ax")
        ]

    st = Status()
    st.length = ctypes.sizeof(Status)
    ctypes.windll.kernel32.GlobalMemoryStatusEx(ctypes.byref(st))
    return int(st.avail) >> 20


def read_raw(raw: Path, kind: str) -> list[dict[str, Any]]:
    path = raw / f"{kind}.jsonl"
    out = []
    if path.exists():
        with open(path, encoding="utf8") as f:
            for line in f:
                try:
                    out.append(json.loads(line))
                except json.JSONDecodeError:  # torn tail after a crash
                    continue
    return out


def windows(root: Path) -> list[Window]:
    """(id, lang, turns, topic) chunks of M's model-written chats; composer text is left out on purpose."""
    m = root / "M"
    comm = {int(c["idx"]): c for c in read_rows(m / "world", "communities")}
    by_channel: dict[str, list[dict[str, str]]] = {}
    where: dict[str, int] = {}
    for s in generate.iter_journal(m / "gen"):
        if comm[int(s["community_idx"])]["lang"] in ("vi", "en"):
            by_channel.setdefault(s["channel_id"], []).extend(
                {"s": t["s"], "t": scrub(t["t"])} for t in s["turns"] if t["t"].strip()
            )
            where[s["channel_id"]] = int(s["community_idx"])
    out = []
    for cid, turns in sorted(by_channel.items()):
        c = comm[where[cid]]
        for i in range(0, len(turns), WINDOW):
            part = turns[i : i + WINDOW]
            if len(part) >= 6:
                out.append((f"{cid}:{i}", str(c["lang"]), part, str(c["topic"])))
    return out


def run(root: Path, *, model: str, quotas: dict[str, int], max_calls: int | None = None) -> dict[str, Any]:
    w = Writer(root, model, quotas)
    stop = w.home / "STOP"
    stop.unlink(missing_ok=True)

    def log(msg: str) -> None:
        with open(w.home / "write.log", "a", encoding="utf8") as f:
            f.write(f"{time.strftime('%Y-%m-%d %H:%M:%S')} {msg}\n")

    if sys.platform == "win32":  # below normal: never compete with the owner's own work
        ctypes.windll.kernel32.SetPriorityClass(ctypes.windll.kernel32.GetCurrentProcess(), 0x4000)
    log(f"started: {len(w.windows)} chat windows, quotas {json.dumps(quotas)}, done {json.dumps(w.done)}")
    calls = 0
    while not stop.exists() and (max_calls is None or calls < max_calls):
        kind = w.next_kind()
        if kind is None:
            log("quotas met")
            break
        for disk in (Path("C:/") if sys.platform == "win32" else Path("/"), root):
            if shutil.disk_usage(disk).free < MIN_FREE_GB * 1e9:
                log(f"stopped: less than {MIN_FREE_GB} GB free on {disk}")
                return dict(w.done)
        calls += 1
        ram = free_ram_mb()
        if calls % 5 == 0 and ram is not None and ram < MIN_RAM_MB:
            # Ollama's prompt cache grows by gigabytes; unloading the model gives it all back.
            w.unload()
            log(f"{ram} MB of memory left: model unloaded, waiting 60 s")
            time.sleep(60)
            continue
        try:
            getattr(w, kind)()
        except (ValueError, KeyError, TypeError) as e:  # the model answered something unusable
            w.rejected[f"{kind}:{type(e).__name__}"] += 1
        except httpx.HTTPError as e:
            log(f"{type(e).__name__}; waiting 30 s")
            time.sleep(30)
        if calls % 50 == 0:
            log(json.dumps({"done": w.done, "labels": w.labels, "rejected": w.rejected}))
    log("stopped " + json.dumps({"done": w.done, "labels": w.labels, "rejected": w.rejected}))
    return dict(w.done)
