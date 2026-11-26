"""Curated lexicons: Vietnamese names, locale table, naming parts, life topics.

Fictional by construction; Vietnamese surname weights approximate public
frequency tables (Nguyễn ~38%). Other locales use Faker's locale providers.
"""

from __future__ import annotations

import random
import re
import unicodedata

from faker import Faker

VN_SURNAMES = {
    "Nguyễn": 38,
    "Trần": 11,
    "Lê": 9.5,
    "Phạm": 7,
    "Hoàng": 4,
    "Huỳnh": 3.1,
    "Phan": 4.5,
    "Vũ": 3.9,
    "Võ": 3,
    "Đặng": 2.1,
    "Bùi": 2,
    "Đỗ": 1.4,
    "Hồ": 1.3,
    "Ngô": 1.3,
    "Dương": 1,
    "Lý": 0.5,
    "Đinh": 0.8,
    "Trương": 0.7,
    "Đoàn": 0.6,
    "Lâm": 0.5,
    "Mai": 0.4,
    "Tạ": 0.3,
    "Hà": 0.5,
    "Lưu": 0.3,
    "Tô": 0.3,
    "Cao": 0.4,
    "Châu": 0.2,
    "Thái": 0.2,
    "Quách": 0.2,
    "Kiều": 0.1,
    "Lương": 0.4,
    "Tăng": 0.1,
    "Triệu": 0.2,
    "Vương": 0.2,
}
VN_MIDDLE_M = [
    "Văn",
    "Hữu",
    "Đức",
    "Minh",
    "Quang",
    "Thanh",
    "Công",
    "Gia",
    "Hoàng",
    "Ngọc",
    "Xuân",
    "Trọng",
    "Tuấn",
    "Bảo",
    "",
]
VN_MIDDLE_F = ["Thị", "Ngọc", "Thanh", "Thu", "Minh", "Phương", "Bảo", "Kim", "Hoài", "Khánh", "Mỹ", "Diệu", "Như", ""]
VN_GIVEN_M = [
    "Anh",
    "Bảo",
    "Bình",
    "Cường",
    "Dũng",
    "Duy",
    "Đạt",
    "Hải",
    "Hiếu",
    "Hoàng",
    "Hùng",
    "Huy",
    "Khang",
    "Khoa",
    "Kiên",
    "Lâm",
    "Long",
    "Lộc",
    "Minh",
    "Nam",
    "Nghĩa",
    "Nhân",
    "Phát",
    "Phong",
    "Phúc",
    "Quân",
    "Quang",
    "Sơn",
    "Tài",
    "Tâm",
    "Thắng",
    "Thành",
    "Thiện",
    "Thịnh",
    "Tiến",
    "Toàn",
    "Trí",
    "Trung",
    "Tuấn",
    "Tùng",
    "Việt",
    "Vinh",
    "Vũ",
    "Khôi",
    "Đăng",
    "Hưng",
    "Luân",
    "Nhật",
    "Sang",
    "Tín",
]
VN_GIVEN_F = [
    "An",
    "Anh",
    "Ánh",
    "Châu",
    "Chi",
    "Diệp",
    "Dung",
    "Duyên",
    "Giang",
    "Hà",
    "Hạnh",
    "Hằng",
    "Hiền",
    "Hoa",
    "Hương",
    "Huyền",
    "Khánh",
    "Lan",
    "Linh",
    "Loan",
    "Mai",
    "My",
    "Nga",
    "Ngân",
    "Ngọc",
    "Nhi",
    "Nhung",
    "Oanh",
    "Phương",
    "Quyên",
    "Quỳnh",
    "Tâm",
    "Thảo",
    "Thư",
    "Thúy",
    "Trang",
    "Trâm",
    "Trinh",
    "Uyên",
    "Vân",
    "Vy",
    "Yến",
    "Hân",
    "Ngân",
    "Tiên",
    "Như",
    "Thơ",
    "Khuê",
    "Lam",
    "Mẫn",
]
VN_NICKNAMES = [
    "Tèo",
    "Bin",
    "Bon",
    "Su",
    "Na",
    "Bé Na",
    "Mít",
    "Cún",
    "Tũn",
    "Ken",
    "Bơ",
    "Sóc",
    "Gấu",
    "Mỡ",
    "Bống",
    "Cà Rốt",
    "Nhím",
    "Sushi",
    "Kem",
    "Bánh Bao",
    "Út",
    "Hai Lúa",
    "Minh Béo",
    "Tý",
    "Mèo Ú",
]

# origin → [(faker locale, ui locale, [timezones], weight)]
ORIGINS: dict[str, list[tuple[str, str, list[str], float]]] = {
    "VN": [
        ("vi_VN", "vi", ["Asia/Ho_Chi_Minh"], 0.9),
        (
            "vi_VN",
            "vi",
            [
                "Australia/Sydney",
                "America/Los_Angeles",
                "Europe/Berlin",
                "Asia/Tokyo",
                "America/Toronto",
                "Europe/Paris",
            ],
            0.1,
        ),
    ],
    "english_speaking": [
        ("en_US", "en", ["America/New_York", "America/Chicago", "America/Los_Angeles"], 0.4),
        ("en_GB", "en", ["Europe/London"], 0.2),
        ("en_AU", "en", ["Australia/Sydney", "Australia/Perth"], 0.15),
        ("en_IN", "en", ["Asia/Kolkata"], 0.1),
        ("en_PH", "en", ["Asia/Manila"], 0.08),
        ("en_US", "en", ["Asia/Singapore"], 0.07),
    ],
    "east_asia": [
        ("ja_JP", "en", ["Asia/Tokyo"], 0.35),
        ("ko_KR", "en", ["Asia/Seoul"], 0.3),
        ("zh_CN", "en", ["Asia/Shanghai"], 0.2),
        ("zh_TW", "en", ["Asia/Taipei"], 0.15),
    ],
    "other_se_asia": [
        ("th_TH", "en", ["Asia/Bangkok"], 0.4),
        ("id_ID", "en", ["Asia/Jakarta"], 0.4),
        ("en_US", "en", ["Asia/Kuala_Lumpur"], 0.2),
    ],
    "europe_latin_america": [
        ("es_ES", "en", ["Europe/Madrid"], 0.2),
        ("es_MX", "en", ["America/Mexico_City"], 0.2),
        ("pt_BR", "en", ["America/Sao_Paulo"], 0.2),
        ("fr_FR", "en", ["Europe/Paris"], 0.15),
        ("de_DE", "en", ["Europe/Berlin"], 0.15),
        ("pl_PL", "en", ["Europe/Warsaw"], 0.1),
    ],
    "other_or_edge": [
        ("ar_AE", "en", ["Asia/Dubai"], 0.3),
        ("he_IL", "en", ["Asia/Jerusalem"], 0.2),
        ("hi_IN", "en", ["Asia/Kolkata"], 0.2),
        ("en_US", "en", ["UTC"], 0.3),
    ],
}

# Language a speaker writes in by origin (for "other" language communities).
WRITING_LANG = {
    "ja_JP": "ja",
    "ko_KR": "ko",
    "zh_CN": "zh",
    "zh_TW": "zh",
    "th_TH": "th",
    "id_ID": "id",
    "es_ES": "es",
    "es_MX": "es",
    "pt_BR": "pt",
    "fr_FR": "fr",
    "de_DE": "de",
    "pl_PL": "pl",
    "ar_AE": "en",
    "he_IL": "en",
    "hi_IN": "en",
}

OCCUPATIONS = {
    "18-24": [
        "sinh viên năm 2",
        "sinh viên năm cuối",
        "thực tập sinh",
        "nhân viên part-time quán cà phê",
        "junior dev",
        "freelance designer",
        "streamer nghiệp dư",
        "nhân viên bán hàng",
        "học nghề đầu bếp",
        "content creator",
    ],
    "25-34": [
        "kỹ sư phần mềm",
        "kế toán",
        "nhân viên marketing",
        "giáo viên tiểu học",
        "điều dưỡng ca đêm",
        "nhân viên ngân hàng",
        "kiến trúc sư",
        "shipper",
        "chủ shop online",
        "data analyst",
        "y tá",
        "nhiếp ảnh gia cưới",
    ],
    "35-44": [
        "trưởng phòng kinh doanh",
        "bác sĩ",
        "chủ quán ăn",
        "kỹ sư cầu đường",
        "giảng viên đại học",
        "PM công ty phần mềm",
        "tài xế công nghệ",
        "phụ huynh hai con, làm HR",
        "luật sư",
        "thợ điện",
    ],
    "45-59": [
        "chủ xưởng gỗ",
        "kỹ sư cơ khí",
        "giáo viên THPT",
        "nhân viên văn phòng lâu năm",
        "dược sĩ",
        "chủ nhà trọ",
        "nông dân trồng cà phê",
        "nhân viên nhà nước",
        "thợ may",
        "quản lý khách sạn",
    ],
    "60-plus": [
        "giáo viên về hưu",
        "kỹ sư về hưu đang học lập trình",
        "bác sĩ về hưu",
        "cựu nhà báo",
        "ông bà nội trợ thích làm vườn",
        "người mê chụp ảnh chim",
        "cựu phi công",
        "hưu trí, đi du lịch bụi",
    ],
}
OCCUPATIONS_EN = {
    "18-24": ["college student", "barista", "junior developer", "art student", "warehouse associate", "intern"],
    "25-34": [
        "nurse on night shifts",
        "software engineer",
        "marketing coordinator",
        "teacher",
        "UX researcher",
        "chef",
    ],
    "35-44": ["project manager", "physiotherapist", "small business owner", "data engineer", "parent working in HR"],
    "45-59": ["civil engineer", "accountant", "high school teacher", "pharmacist", "logistics manager"],
    "60-plus": [
        "retired teacher",
        "retired engineer learning Python",
        "retired nurse",
        "birdwatcher",
        "volunteer guide",
    ],
}

LIFE_TOPICS_VI = [
    "ăn gì tối nay",
    "kẹt xe giờ tan tầm",
    "trời nồm ẩm",
    "nắng nóng",
    "giá xăng",
    "tiền nhà tăng",
    "đi chợ cuối tuần",
    "mua đồ cũ",
    "con mèo nhà hàng xóm",
    "phim mới chiếu rạp",
    "lịch nghỉ lễ",
    "về quê ăn Tết",
    "deadline cuối tháng",
    "sếp mới",
    "làm thêm giờ",
    "đi khám răng",
    "mất ngủ",
    "tập thể dục buổi sáng",
    "đặt đồ ăn online",
    "bão sắp vào",
    "mưa ngập đường",
    "cà phê muối",
    "quán bún mới mở",
    "điện thoại sập nguồn",
    "học thêm tiếng Anh",
    "bóng đá cuối tuần",
    "playlist đi làm",
    "chuyện cưới hỏi",
    "đám giỗ",
    "nuôi cây trong nhà",
    "dọn nhà",
    "xe máy hư",
    "đi Đà Lạt",
    "lương tháng 13",
    "chuyển việc",
    "thức khuya xem bóng",
    "giá vé máy bay",
    "tiền điện tháng này",
    "đổi điện thoại",
]
LIFE_TOPICS_EN = [
    "dinner plans",
    "rent going up",
    "commute delays",
    "weekend farmers market",
    "bad sleep",
    "new coffee place",
    "weather turning cold",
    "a neighbor's dog",
    "a show everyone's watching",
    "holiday travel",
    "job interview nerves",
    "fixing a bike",
    "gym routine",
    "power outage",
    "grocery prices",
    "moving apartments",
    "a concert last night",
    "learning to cook",
    "phone battery dying",
    "taxes",
    "a long work week",
    "trying a new hobby",
]
SOCIAL_TOPICS_VI = [
    "giá nhà ở thành phố lớn",
    "giao thông công cộng",
    "văn hoá làm thêm giờ",
    "học thêm có cần không",
    "quyền riêng tư số",
    "không gian công cộng cho trẻ em",
    "tiếp cận cho người khuyết tật",
    "rác thải nhựa",
    "làm việc từ xa",
    "áp lực đồng trang lứa",
    "chi phí nuôi con",
    "xe điện",
    "bảo hiểm y tế",
    "lương khởi điểm",
    "AI thay thế việc làm",
]
SOCIAL_TOPICS_EN = [
    "cost of living",
    "public transport",
    "remote work",
    "digital privacy",
    "housing",
    "work-life balance",
    "accessibility in cities",
    "sustainability",
    "four-day work week",
    "screen time",
]
VN_PLACES = [
    "Sài Gòn",
    "Hà Nội",
    "Đà Nẵng",
    "Huế",
    "Cần Thơ",
    "Hải Phòng",
    "Đà Lạt",
    "Nha Trang",
    "Quy Nhơn",
    "Biên Hoà",
    "Vũng Tàu",
    "Buôn Ma Thuột",
    "Thủ Đức",
    "Gò Vấp",
    "Cầu Giấy",
    "Long Biên",
    "Hội An",
    "Vinh",
]
GROUP_WORDS_VI = ["Hội", "CLB", "Nhóm", "Góc", "Xóm", "Hội những người", "Cộng đồng", "Trạm", "Tổ", "Quán", "Nhà"]
GROUP_WORDS_EN = ["Club", "Circle", "Collective", "Corner", "Guild", "Hub", "Society", "Crew", "Lounge", "Lab", "Den"]

EMOJI_COMMON = [
    "👍",
    "❤️",
    "😂",
    "🔥",
    "🎉",
    "😮",
    "😢",
    "👀",
    "🙏",
    "💯",
    "😅",
    "🤣",
    "👏",
    "✨",
    "🥲",
    "😍",
    "🤔",
    "🙌",
    "💪",
    "☕",
]
NONLEXICAL_VI = [
    "=)))",
    ":))",
    "haha",
    "kkk",
    "ok",
    "oke",
    "uk",
    "ừ",
    "+1",
    "😂",
    "👍",
    "🤣",
    "hihi",
    "ờ",
    "trời",
    "ủa?",
    "đc",
    "ò",
]
NONLEXICAL_EN = ["lol", "haha", "ok", "+1", "😂", "👍", "same", "lmao", "yep", "nice", "🙏", "omg", "fr", "true"]

AVATAR_SEEDS = [
    "aurora",
    "nexus",
    "orbit",
    "pulse",
    "quartz",
    "signal",
    "vertex",
    "willow",
    "zenith",
    "cascade",
    "ember",
    "flux",
    "glyph",
    "harbor",
    "ivory",
    "jade",
]

_FAKERS: dict[str, Faker] = {}


def faker(locale: str) -> Faker:
    if locale not in _FAKERS:
        _FAKERS[locale] = Faker(locale)
    return _FAKERS[locale]


def ascii_fold(s: str) -> str:
    s = s.replace("đ", "d").replace("Đ", "D")
    return "".join(c for c in unicodedata.normalize("NFD", s) if unicodedata.category(c) != "Mn")


def slugify(s: str, max_len: int = 60) -> str:
    out = re.sub(r"[^a-z0-9]+", "-", ascii_fold(s).lower()).strip("-")
    return out[:max_len].strip("-") or "c"


def handle_base(name: str) -> str:
    out = re.sub(r"[^a-z0-9]+", "_", ascii_fold(name).lower()).strip("_")
    return out[:24] or "user"


def vn_name(r: random.Random) -> tuple[str, str]:
    """(full name, first name) — given name last, Vietnamese order."""
    return vn_name_g(r)[:2]  # type: ignore[return-value]


def vn_name_g(r: random.Random) -> tuple[str, str, str]:
    """(full name, first name, gender f|m)."""
    sur = r.choices(list(VN_SURNAMES), weights=list(VN_SURNAMES.values()), k=1)[0]
    female = r.random() < 0.5
    middle = r.choice(VN_MIDDLE_F if female else VN_MIDDLE_M)
    given = r.choice(VN_GIVEN_F if female else VN_GIVEN_M)
    full = " ".join(p for p in (sur, middle, given) if p)
    return full, given, "f" if female else "m"


def locale_name(r: random.Random, faker_locale: str) -> tuple[str, str, str]:
    """(full name, first name, gender f|m|x)."""
    if faker_locale == "vi_VN":
        return vn_name_g(r)
    full, first = _other_name(r, faker_locale)
    return full, first, "x"


def _other_name(r: random.Random, faker_locale: str) -> tuple[str, str]:
    f = faker(faker_locale)
    f.seed_instance(r.getrandbits(48))
    first, last = f.first_name(), f.last_name()
    if faker_locale in ("ja_JP", "zh_CN", "zh_TW", "ko_KR"):
        # Native script (family name first) for about half; romanised where Faker offers it.
        if faker_locale == "ja_JP" and r.random() < 0.5:
            fr, lr = f.first_romanized_name(), f.last_romanized_name()
            return f"{fr} {lr}", fr
        if faker_locale == "zh_CN" and r.random() < 0.4:
            rn = str(f.romanized_name())
            return rn, rn.split(maxsplit=1)[0]
        return f"{last}{first}", first
    return f"{first} {last}", first
