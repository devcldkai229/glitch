"""File parsers (plan §4.2). Pure functions over bytes: no network, no DB.

They run inside a child process (`isolation.run_parse`), so a hostile file can
only waste that process: it is killed at the timeout. Every refusal is a
`ParseRejected` with a bounded code, never file content.
"""

# Libraries load lazily: the child process imports only the parser it needs, and
# the OCR stack is an optional extra.
# ruff: noqa: PLC0415
from __future__ import annotations

import io
import re
import zipfile
from collections.abc import Callable
from html.parser import HTMLParser
from typing import Any

from lens.domain.model import (
    MAX_FILE_BYTES,
    MAX_PDF_PAGES,
    MAX_TEXT_CHARS,
    MAX_UNZIPPED_BYTES,
    MAX_XLSX_CELLS,
    MAX_ZIP_MEMBERS,
    MAX_ZIP_RATIO,
    Parsed,
    ParseRejected,
    Segment,
)

TEXT_TYPES = {
    "text/plain",
    "text/markdown",
    "text/csv",
    "application/json",
    "text/x-python",
    "application/x-yaml",
    "text/yaml",
}
TEXT_EXTENSIONS = {
    ".txt", ".md", ".csv", ".json", ".yaml", ".yml", ".py", ".go", ".ts", ".tsx", ".js", ".jsx",
    ".java", ".kt", ".rs", ".c", ".h", ".cpp", ".cs", ".rb", ".php", ".sql", ".sh", ".ps1", ".toml", ".ini",
}  # fmt: skip
IMAGE_TYPES = {"image/png", "image/jpeg", "image/webp"}
DOCX = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
XLSX = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

TEXT_LINES_PER_SEGMENT = 60
XLSX_ROWS_PER_SEGMENT = 50
OCR_MIN_PAGE_CHARS = 20  # a PDF page with less text than this is treated as scanned


def detect_format(content_type: str, filename: str) -> str:
    """pdf | docx | xlsx | image | html | text, or ParseRejected('unsupported_type')."""
    ct = (content_type or "").split(";")[0].strip().lower()
    ext = ("." + filename.rsplit(".", 1)[-1].lower()) if "." in (filename or "") else ""
    if ct == "application/pdf" or ext == ".pdf":
        return "pdf"
    if ct == DOCX or ext == ".docx":
        return "docx"
    if ct == XLSX or ext == ".xlsx":
        return "xlsx"
    if ct in IMAGE_TYPES or ext in (".png", ".jpg", ".jpeg", ".webp"):
        return "image"
    if ct in ("text/html", "application/xhtml+xml") or ext in (".html", ".htm"):
        return "html"
    if ct.startswith("text/") or ct in TEXT_TYPES or ext in TEXT_EXTENSIONS:
        return "text"
    raise ParseRejected("unsupported_type")


def check_zip(data: bytes) -> None:
    """DOCX/XLSX are zip files: refuse bombs before any library opens them."""
    try:
        with zipfile.ZipFile(io.BytesIO(data)) as z:
            infos = z.infolist()
    except zipfile.BadZipFile as e:
        raise ParseRejected("corrupt_file") from e
    if len(infos) > MAX_ZIP_MEMBERS:
        raise ParseRejected("zip_bomb")
    total = sum(i.file_size for i in infos)
    packed = max(1, sum(i.compress_size for i in infos))
    if total > MAX_UNZIPPED_BYTES or total / packed > MAX_ZIP_RATIO:
        raise ParseRejected("zip_bomb")


class _Text:
    """Keeps the extracted text under MAX_TEXT_CHARS across segments."""

    def __init__(self) -> None:
        self.left = MAX_TEXT_CHARS
        self.segments: list[Segment] = []

    def add(self, anchor: str, text: str) -> bool:
        text = text.strip()
        if not text:
            return self.left > 0
        if self.left <= 0:
            return False
        text = text[: self.left]
        self.left -= len(text)
        self.segments.append(Segment(anchor=anchor, text=text))
        return self.left > 0


OcrFn = Callable[[Any], str]


def parse_text(data: bytes) -> Parsed:
    text = data.decode("utf-8", errors="replace")
    if "\x00" in text[:8192]:
        raise ParseRejected("binary_content")
    lines = text.splitlines()
    out = _Text()
    for start in range(0, len(lines), TEXT_LINES_PER_SEGMENT):
        block = lines[start : start + TEXT_LINES_PER_SEGMENT]
        end = start + len(block)
        if not out.add(f"L{start + 1}-L{end}", "\n".join(block)):
            break
    return Parsed(parser="text@1", segments=tuple(out.segments))


class _HtmlText(HTMLParser):
    """Visible text of a page, split at headings. stdlib only: no scripts run,
    nothing is fetched (images, frames and links are ignored)."""

    SKIP = frozenset({"script", "style", "noscript", "template", "svg", "head", "iframe", "object", "canvas"})
    BLOCK = frozenset(
        {"p", "div", "li", "tr", "br", "section", "article", "pre", "blockquote", "table", "ul", "ol", "dd", "dt"}
    )
    HEADINGS = frozenset({"h1", "h2", "h3", "h4"})

    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self.skip = 0
        self.heading: list[str] | None = None
        self.anchor = "top"
        self.buf: list[str] = []
        self.out = _Text()
        self.full = False

    def _flush(self) -> None:
        text = re.sub(r"[ \t]+", " ", "".join(self.buf))
        text = re.sub(r"\n\s*\n+", "\n\n", text).strip()
        self.buf = []
        if text and not self.full and not self.out.add(self.anchor, text):
            self.full = True

    def handle_starttag(self, tag: str, attrs: Any) -> None:
        if tag in self.SKIP:
            self.skip += 1
        elif tag in self.HEADINGS and not self.skip:
            self._flush()
            self.heading = []
        elif tag in self.BLOCK:
            self.buf.append("\n")

    def handle_endtag(self, tag: str) -> None:
        if tag in self.SKIP:
            self.skip = max(0, self.skip - 1)
        elif tag in self.HEADINGS and self.heading is not None:
            title = re.sub(r"\s+", " ", "".join(self.heading)).strip()
            self.anchor = ("#" + title[:120]) if title else self.anchor
            self.buf.append(title + "\n")
            self.heading = None
        elif tag in self.BLOCK:
            self.buf.append("\n")

    def handle_data(self, data: str) -> None:
        if self.skip or self.full:
            return
        if self.heading is not None:
            self.heading.append(data)
        else:
            self.buf.append(data)


def parse_html(data: bytes) -> Parsed:
    text = data.decode("utf-8", errors="replace")
    if "\x00" in text[:8192]:
        raise ParseRejected("binary_content")
    p = _HtmlText()
    try:
        p.feed(text)
        p.close()
    except AssertionError as e:  # malformed markup the stdlib parser gives up on
        raise ParseRejected("corrupt_file") from e
    p._flush()
    if not p.out.segments:
        raise ParseRejected("no_text")
    return Parsed(parser="html@1", segments=tuple(p.out.segments))


def parse_pdf(data: bytes, *, ocr: OcrFn | None, ocr_budget: int) -> Parsed:
    from pypdf import PdfReader
    from pypdf.errors import PdfReadError

    try:
        reader = PdfReader(io.BytesIO(data))
        if reader.is_encrypted and not reader.decrypt(""):
            raise ParseRejected("encrypted")
        pages = reader.pages
        n = len(pages)
    except ParseRejected:
        raise
    except (PdfReadError, ValueError, KeyError, TypeError) as e:
        raise ParseRejected("corrupt_file") from e
    if n > MAX_PDF_PAGES:
        raise ParseRejected("too_many_pages")
    out = _Text()
    scanned: list[int] = []
    for i in range(n):
        try:
            text = pages[i].extract_text() or ""
        except Exception:
            text = ""
        if len(text.strip()) < OCR_MIN_PAGE_CHARS:
            scanned.append(i)
            continue
        if not out.add(f"p.{i + 1}", text):
            break
    ocr_units = 0
    if scanned and ocr is not None and ocr_budget > 0:
        import pypdfium2 as pdfium  # optional extra `ocr`

        doc = pdfium.PdfDocument(data)
        try:
            for i in scanned[:ocr_budget]:
                image = doc[i].render(scale=2).to_pil()
                ocr_units += 1
                out.add(f"p.{i + 1}", ocr(image))
        finally:
            doc.close()
    segments = sorted(out.segments, key=lambda s: int(s.anchor[2:]))
    if not segments and scanned:
        raise ParseRejected("ocr_unavailable" if ocr is None else "ocr_budget" if ocr_budget <= 0 else "no_text")
    return Parsed(parser="pypdf@1", segments=tuple(segments), ocr_units=ocr_units)


_HEADING = re.compile(r"^(heading|title)\s*\d*$", re.IGNORECASE)


def parse_docx(data: bytes) -> Parsed:
    check_zip(data)
    import docx

    try:
        document = docx.Document(io.BytesIO(data))
    except Exception as e:
        raise ParseRejected("corrupt_file") from e
    out = _Text()
    heading = "start"
    buf: list[str] = []

    def flush() -> bool:
        ok = out.add(heading, "\n".join(buf))
        buf.clear()
        return ok

    for para in document.paragraphs:
        style = (para.style.name if para.style is not None else "") or ""
        if _HEADING.match(style.strip()) and para.text.strip():
            if not flush():
                break
            heading = para.text.strip()[:120]
        buf.append(para.text)
    flush()
    for t_index, table in enumerate(document.tables, start=1):
        rows = ["\t".join(cell.text.strip() for cell in row.cells) for row in table.rows]
        if not out.add(f"table {t_index}", "\n".join(rows)):
            break
    return Parsed(parser="python-docx@1", segments=tuple(out.segments))


def _col(n: int) -> str:
    s = ""
    while n > 0:
        n, r = divmod(n - 1, 26)
        s = chr(65 + r) + s
    return s


def parse_xlsx(data: bytes) -> Parsed:
    check_zip(data)
    import openpyxl

    try:
        wb = openpyxl.load_workbook(io.BytesIO(data), read_only=True, data_only=True)
    except Exception as e:
        raise ParseRejected("corrupt_file") from e
    out = _Text()
    cells = 0
    try:
        for ws in wb.worksheets:
            rows: list[str] = []
            first = 1
            width = 1
            for r_index, row in enumerate(ws.iter_rows(values_only=True), start=1):
                cells += len(row)
                if cells > MAX_XLSX_CELLS:
                    raise ParseRejected("too_many_cells")
                width = max(width, len(row))
                rows.append("\t".join("" if v is None else str(v) for v in row))
                if len(rows) == XLSX_ROWS_PER_SEGMENT:
                    out.add(f"{ws.title}!A{first}:{_col(width)}{r_index}", "\n".join(rows))
                    rows, first = [], r_index + 1
            if rows:
                out.add(f"{ws.title}!A{first}:{_col(width)}{first + len(rows) - 1}", "\n".join(rows))
    finally:
        wb.close()
    return Parsed(parser="openpyxl@1", segments=tuple(out.segments))


def parse_image(data: bytes, *, ocr: OcrFn | None, ocr_budget: int) -> Parsed:
    if ocr is None:
        raise ParseRejected("ocr_unavailable")
    if ocr_budget <= 0:
        raise ParseRejected("ocr_budget")
    from PIL import Image, UnidentifiedImageError

    Image.MAX_IMAGE_PIXELS = 40_000_000  # decompression-bomb guard
    try:
        image = Image.open(io.BytesIO(data))
        image.load()
    except (UnidentifiedImageError, OSError, Image.DecompressionBombError) as e:
        raise ParseRejected("corrupt_file") from e
    text = ocr(image.convert("RGB"))
    if not text.strip():
        raise ParseRejected("no_text")
    return Parsed(parser="rapidocr@1", segments=(Segment(anchor="image", text=text),), ocr_units=1)


def parse(data: bytes, content_type: str, filename: str, *, ocr: OcrFn | None, ocr_budget: int) -> Parsed:
    if len(data) > MAX_FILE_BYTES:
        raise ParseRejected("too_large")
    kind = detect_format(content_type, filename)
    if kind == "pdf":
        return parse_pdf(data, ocr=ocr, ocr_budget=ocr_budget)
    if kind == "docx":
        return parse_docx(data)
    if kind == "xlsx":
        return parse_xlsx(data)
    if kind == "image":
        return parse_image(data, ocr=ocr, ocr_budget=ocr_budget)
    if kind == "html":
        return parse_html(data)
    return parse_text(data)
