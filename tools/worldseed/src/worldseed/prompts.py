"""Versioned session prompt. Output contract: one message per line, `x|seconds|text`."""

from __future__ import annotations

import hashlib
import json
from typing import Any

from .core import load_json

PROMPT_VERSION = "session.v2"

_INTENT_VI = {
    "casual_life": "tán gẫu chuyện đời thường, không cần đúng chủ đề nhóm",
    "discussion": "bàn luận, có ý kiến khác nhau, không cần đi đến kết luận",
    "sharing": "một người chia sẻ thứ vừa xem/đọc/làm được, người khác phản ứng",
    "qa": "một người hỏi, người khác trả lời theo kinh nghiệm, có thể hỏi lại cho rõ",
    "planning": "lên kế hoạch hoặc chốt một việc cụ thể",
    "announcement": "một người quản lý đăng thông báo ngắn gọn, rõ ràng",
    "short": "vài câu ngắn qua lại, phản ứng nhanh",
}
_INTENT_EN = {
    "casual_life": "casual everyday chat, not necessarily about the group's topic",
    "discussion": "a discussion with different opinions, no neat conclusion needed",
    "sharing": "someone shares something they saw/read/made, others react",
    "qa": "someone asks, others answer from experience, maybe a follow-up question",
    "planning": "planning or settling something concrete",
    "announcement": "a moderator posts a short, clear announcement",
    "short": "a few quick back-and-forth replies",
}
_LANG_NAME = {
    "ja": "Japanese",
    "ko": "Korean",
    "zh": "Simplified Chinese",
    "th": "Thai",
    "es": "Spanish",
    "en": "English",
    "pt": "Portuguese",
    "fr": "French",
    "de": "German",
    "id": "Indonesian",
    "pl": "Polish",
}

_VOICE_VI = {
    "formality": {"casual": "thoải mái", "neutral": "bình thường", "careful": "chỉn chu"},
    "length": {
        "fragmented": "nhắn từng mẩu rất ngắn",
        "short": "câu ngắn",
        "mixed": "lúc ngắn lúc dài",
        "detailed": "hay viết dài, kể chi tiết",
    },
    "punctuation": {"minimal": "ít dấu câu", "standard": "dấu câu bình thường", "expressive": "hay dùng !!! hoặc ..."},
    "emoji": {"rare": "hiếm khi dùng emoji", "occasional": "thỉnh thoảng emoji", "frequent": "hay dùng emoji/=)))"},
    "diacritics": {
        "standard": "gõ có dấu",
        "occasional_omission": "đôi khi lười gõ dấu",
        "frequent_omission": "thường gõ không dấu",
    },
    "code_switching": {
        "rare": "ít chen tiếng Anh",
        "contextual": "chen từ tiếng Anh khi nói chuyện chuyên môn",
        "frequent": "hay chen tiếng Anh",
    },
}


def _age_num(band: str) -> int:
    return {"18-24": 21, "25-34": 29, "35-44": 39, "45-59": 52, "60-plus": 66}.get(band, 30)


def address_vi(speaker: dict[str, Any], other: dict[str, Any]) -> str:
    """How `speaker` addresses `other` (relation-aware, never random)."""
    gap = _age_num(other["age_band"]) - _age_num(speaker["age_band"])
    og = other.get("gender", "x")
    if gap >= 25:
        return "gọi là " + ("cô" if og == "f" else "chú" if og == "m" else "anh/chị") + ", xưng cháu hoặc em"
    if gap >= 6:
        return "gọi là " + ("chị" if og == "f" else "anh" if og == "m" else "anh/chị") + ", xưng em"
    if gap <= -25:
        return "gọi là cháu/em hoặc tên, xưng cô/chú hoặc mình"
    if gap <= -6:
        return "gọi là em hoặc tên, xưng " + (
            "chị" if speaker.get("gender") == "f" else "anh" if speaker.get("gender") == "m" else "mình"
        )
    return "ngang hàng: mình/bạn hoặc tui/ông/bà; thân lắm mới tao/mày"


def speaker_card(sp: dict[str, Any], others: list[dict[str, Any]], vi: bool) -> str:
    v = sp["voice"]
    if vi:
        bits = [
            _VOICE_VI[k][v[k]] for k in ("formality", "length", "punctuation", "emoji", "diacritics", "code_switching")
        ]
        addr = "; ".join(f"với {o['letter']}: {address_vi(sp, o)}" for o in others[:3])
        return (
            f"{sp['letter']} = {sp['name']} ({sp['age_band'].replace('-plus', '+')} tuổi, {sp['occupation']}): "
            f"{', '.join(bits)}. Xưng hô {addr}."
        )
    style = f"{v['formality']}, {v['length']} messages, emoji {v['emoji']}"
    lang = _LANG_NAME.get(sp.get("write_lang", "en"), "English")
    return f"{sp['letter']} = {sp['name']} ({sp['age_band'].replace('-plus', '+')}, {sp['occupation']}; writes in {lang}): {style}."


_EXAMPLES: dict[str, list[str]] = {}


def examples(lang: str, k: int, r: Any) -> str:
    """A couple of starter sessions as *style hints* (never copied: the validator rejects overlap)."""
    key = "vi" if lang in ("vi", "mixed") else "en" if lang == "en" else "mixed"
    if key not in _EXAMPLES:
        from .core import PACK_ROOT

        rows = []
        for f in (PACK_ROOT / "corpus/conversations").glob("*.jsonl"):
            for line in f.read_text(encoding="utf8").splitlines():
                if line.strip():
                    s = json.loads(line)
                    if (
                        (key == "vi" and s["language"] == "vi")
                        or (key == "en" and s["language"] == "en")
                        or (key == "mixed" and s["language"] not in ("vi", "en"))
                    ):
                        rows.append("\n".join(f"{t['speaker']}|{t['body']}" for t in s["turns"]))
        _EXAMPLES[key] = rows
    pool = _EXAMPLES[key]
    return "\n---\n".join(r.sample(pool, min(k, len(pool))))


def build(
    plan: dict[str, Any], ctx: dict[str, Any], r: Any, n: int | None = None, previous: list[str] | None = None
) -> tuple[str, str]:
    """Returns (system, user) prompts. `previous` = last lines when continuing a long session."""
    lang = plan["lang"]
    vi = lang in ("vi", "mixed")
    speakers = ctx["speakers"]
    letters = ", ".join(s["letter"] for s in speakers)
    n = n or plan["n_turns"]
    prev = "\n".join(previous or [])
    cont_vi = (
        f"\nĐoạn chat đang diễn ra, viết tiếp tự nhiên sau các dòng này (không lặp lại):\n{prev}" if previous else ""
    )
    cont_en = (
        f"\nThe chat is ongoing; continue naturally after these lines (do not repeat them):\n{prev}" if previous else ""
    )
    cards = "\n".join(speaker_card(s, [o for o in speakers if o is not s], vi) for s in speakers)
    fact = ctx.get("fact")
    if vi:
        system = (
            "Bạn viết lại đoạn chat nhóm như người Việt thật nhắn tin trên app cộng đồng. Viết tự nhiên, ngắn gọn, đúng "
            "giọng từng người, có thể lỗi gõ nhẹ, viết tắt (mn, ko, đc, r, ib) khi hợp với người đó. Không văn mẫu, không "
            "giảng giải, không kết luận đạo lý, không chào hỏi kiểu email. Không ai xưng 'Tôi' trừ khi người đó chỉn chu "
            "và nói với người lạ. Không phải ai cũng trả lời; có người nhắn 2-3 dòng liên tiếp; có thể lạc đề. "
            "Thỉnh thoảng mới gọi ai đó bằng @chữ_cái, không phải tin nào cũng @. Mỗi ý chỉ nói một lần, không lặp lại "
            "câu người khác. Chỉ in các dòng chat theo định dạng `người|nội dung`, không thêm gì khác."
        )
        mixed = "\nNhóm song ngữ: một số người nhắn tiếng Anh hoặc trộn Anh–Việt tự nhiên." if lang == "mixed" else ""
        user = (
            f"Nhóm: {ctx['community_name']} — {ctx['community_desc']}\nKênh: #{ctx['channel_name']}"
            f"{' (trong một thread trả lời tin trước đó)' if plan.get('thread_anchor') else ''}\n"
            f"Thời điểm: {ctx['local_time']}\nNgười tham gia:\n{cards}{mixed}\n"
            f"Tình huống: {_INTENT_VI[plan['intent']]}. Gợi ý chủ đề: {plan['topic_seed']}.\n"
            + (f"BẮT BUỘC có một tin nhắn nói rõ thông tin này (giữ nguyên ngày/giờ/số): {fact}\n" if fact else "")
            + f"Viết khoảng {n} dòng, chỉ dùng người: {letters}.{cont_vi}\n"
            f"Ví dụ định dạng (chỉ tham khảo giọng, không chép):\n{examples(lang, 2, r)}"
        )
    else:
        target = _LANG_NAME.get(lang, "English")
        system = (
            f"You write a group chat the way real people text in a community app. Language: {target} "
            "(people may slip in other languages if that fits them). Short, natural, distinct voices, small typos are fine, "
            "no formal greetings, no lectures, no neat moral conclusions. Not everyone replies; someone may send 2-3 lines "
            "in a row; topics can drift. Use @letter mentions rarely. Never repeat a point already made. "
            "Output only chat lines as `speaker|text`, nothing else."
        )
        user = (
            f"Group: {ctx['community_name']} — {ctx['community_desc']}\nChannel: #{ctx['channel_name']}"
            f"{' (inside a reply thread)' if plan.get('thread_anchor') else ''}\n"
            f"Local time: {ctx['local_time']}\nPeople:\n{cards}\n"
            f"Situation: {_INTENT_EN[plan['intent']]}. Topic hint: {plan['topic_seed']}.\n"
            + (
                f"MUST include one message that states this clearly (keep dates/times/numbers exact): {fact}\n"
                if fact
                else ""
            )
            + f"Write about {n} lines using only: {letters}.{cont_en}\n"
            f"Format example (style only, do not copy):\n{examples(lang, 2, r)}"
        )
    return system, user


def prompt_hash(system: str) -> str:
    return hashlib.sha256((PROMPT_VERSION + system).encode()).hexdigest()[:16]


def topic_label(topic: str, vi: bool) -> str:
    t = load_json(f"corpus/topics/{topic}.json")
    return str(t["label_vi" if vi else "label_en"])
