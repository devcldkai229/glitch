"""Relative time phrases in a question → a time range (code, not an LLM call).

"Tuần trước nhóm chốt deadline là ngày nào?" narrows retrieval to last week.
Unknown phrasing returns no range (search everything readable).
"""

from __future__ import annotations

import re
import unicodedata
from dataclasses import dataclass
from datetime import date, datetime, time, timedelta
from zoneinfo import ZoneInfo


@dataclass(frozen=True)
class TimeRange:
    start: datetime
    end: datetime


def _fold(text: str) -> str:
    text = text.lower().replace("đ", "d")
    return "".join(c for c in unicodedata.normalize("NFD", text) if unicodedata.category(c) != "Mn")


def _day(d: date, tz: ZoneInfo) -> datetime:
    return datetime.combine(d, time.min, tzinfo=tz)


def _month_start(d: date) -> date:
    return d.replace(day=1)


# "2 tuần qua" / "mấy tháng qua" mean longer than one: do not narrow to one.
_NOT_COUNTED = r"(?<!\d )(?<!hai )(?<!ba )(?<!bon )(?<!may )(?<!vai )(?<!nhieu )(?<!nhung )(?<!cac )"
_LAST_N_DAYS = re.compile(r"\b(?:(\d{1,3}) ngay (?:qua|gan day|truoc)|(?:last|past) (\d{1,3}) days?)\b")


def parse_time_range(question: str, now: datetime, tz_name: str) -> TimeRange | None:
    tz = ZoneInfo(tz_name)
    local = now.astimezone(tz)
    today = local.date()
    q = _fold(question)
    week_start = today - timedelta(days=today.weekday())

    m = _LAST_N_DAYS.search(q)
    if m:
        n = int(m.group(1) or m.group(2))
        if 0 < n <= 365:
            return TimeRange(_day(today - timedelta(days=n), tz), local)

    rules: list[tuple[str, TimeRange]] = [
        (r"\b(hom kia)\b", TimeRange(_day(today - timedelta(days=2), tz), _day(today - timedelta(days=1), tz))),
        (r"\b(hom qua|yesterday)\b", TimeRange(_day(today - timedelta(days=1), tz), _day(today, tz))),
        (r"\b(hom nay|today)\b", TimeRange(_day(today, tz), local)),
        (
            r"\b(tuan truoc|tuan roi|last week)\b",
            TimeRange(_day(week_start - timedelta(days=7), tz), _day(week_start, tz)),
        ),
        (rf"{_NOT_COUNTED}\b(tuan qua|past week)\b", TimeRange(_day(today - timedelta(days=7), tz), local)),
        (rf"{_NOT_COUNTED}\b(thang qua|past month)\b", TimeRange(_day(today - timedelta(days=30), tz), local)),
        (r"\b(tuan nay|this week)\b", TimeRange(_day(week_start, tz), local)),
        (
            r"\b(thang truoc|thang roi|last month)\b",
            TimeRange(_day(_month_start(_month_start(today) - timedelta(days=1)), tz), _day(_month_start(today), tz)),
        ),
        (r"\b(thang nay|this month)\b", TimeRange(_day(_month_start(today), tz), local)),
    ]
    for pattern, rng in rules:
        if re.search(pattern, q):
            return rng
    return None
