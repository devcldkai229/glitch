"""Parsers and their R5 limits: formats, bombs, corrupt and oversized files."""

from __future__ import annotations

import io
import zipfile

import pytest

from lens.application.isolation import run_parse
from lens.application.parsing import DOCX, XLSX, check_zip, detect_format, parse
from lens.domain.model import MAX_FILE_BYTES, ParseRejected


def _pdf(pages: list[str]) -> bytes:
    """A minimal valid PDF with one text line per page."""
    objs: list[bytes] = []
    kids = " ".join(f"{3 + 2 * i} 0 R" for i in range(len(pages)))
    objs.append(b"<< /Type /Catalog /Pages 2 0 R >>")
    objs.append(f"<< /Type /Pages /Kids [{kids}] /Count {len(pages)} >>".encode())
    font_id = 3 + 2 * len(pages)
    for i, text in enumerate(pages):
        content = f"BT /F1 12 Tf 72 720 Td ({text}) Tj ET".encode()
        objs.append(
            f"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents {4 + 2 * i} 0 R "
            f"/Resources << /Font << /F1 {font_id} 0 R >> >> >>".encode()
        )
        objs.append(b"<< /Length %d >>\nstream\n" % len(content) + content + b"\nendstream")
    objs.append(b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
    out = io.BytesIO()
    out.write(b"%PDF-1.4\n")
    offsets = []
    for n, body in enumerate(objs, start=1):
        offsets.append(out.tell())
        out.write(b"%d 0 obj\n" % n + body + b"\nendobj\n")
    xref = out.tell()
    out.write(b"xref\n0 %d\n0000000000 65535 f \n" % (len(objs) + 1))
    for off in offsets:
        out.write(b"%010d 00000 n \n" % off)
    out.write(b"trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n" % (len(objs) + 1, xref))
    return out.getvalue()


def test_detect_format() -> None:
    assert detect_format("application/pdf", "x") == "pdf"
    assert detect_format("", "spec.DOCX") == "docx"
    assert detect_format(XLSX, "") == "xlsx"
    assert detect_format("image/png", "a.png") == "image"
    assert detect_format("application/octet-stream", "main.go") == "text"
    with pytest.raises(ParseRejected) as e:
        detect_format("application/zip", "a.zip")
    assert e.value.code == "unsupported_type"


def test_text_anchors_are_line_ranges() -> None:
    data = "\n".join(f"line {i}" for i in range(1, 131)).encode()
    p = parse(data, "text/plain", "a.txt", ocr=None, ocr_budget=0)
    assert [s.anchor for s in p.segments] == ["L1-L60", "L61-L120", "L121-L130"]


def test_binary_disguised_as_text_is_rejected() -> None:
    with pytest.raises(ParseRejected) as e:
        parse(b"\x00\x01\x02" * 100, "text/plain", "a.txt", ocr=None, ocr_budget=0)
    assert e.value.code == "binary_content"


def test_pdf_text_by_page() -> None:
    p = parse(_pdf(["Hello webhook signature page one", "Second page talks about retries"]), "application/pdf",
              "s.pdf", ocr=None, ocr_budget=0)  # fmt: skip
    assert p.parser.startswith("pypdf")
    assert [s.anchor for s in p.segments] == ["p.1", "p.2"]
    assert "webhook" in p.segments[0].text


def test_scanned_pdf_without_ocr_says_so() -> None:
    with pytest.raises(ParseRejected) as e:
        parse(_pdf([""]), "application/pdf", "scan.pdf", ocr=None, ocr_budget=10)
    assert e.value.code == "ocr_unavailable"


def test_corrupt_pdf() -> None:
    with pytest.raises(ParseRejected) as e:
        parse(b"%PDF-1.4\nnot really a pdf", "application/pdf", "x.pdf", ocr=None, ocr_budget=0)
    assert e.value.code == "corrupt_file"


def test_docx_headings_become_anchors() -> None:
    import docx

    d = docx.Document()
    d.add_paragraph("Intro text")
    d.add_heading("Retry policy", level=1)
    d.add_paragraph("Retries back off exponentially.")
    t = d.add_table(rows=1, cols=2)
    t.cell(0, 0).text, t.cell(0, 1).text = "key", "value"
    buf = io.BytesIO()
    d.save(buf)
    p = parse(buf.getvalue(), DOCX, "spec.docx", ocr=None, ocr_budget=0)
    anchors = [s.anchor for s in p.segments]
    assert anchors[:2] == ["start", "Retry policy"]
    assert "table 1" in anchors
    assert "exponentially" in p.segments[1].text


def test_xlsx_ranges() -> None:
    import openpyxl

    wb = openpyxl.Workbook()
    ws = wb.active
    assert ws is not None
    ws.title = "Plan"
    for r in range(1, 61):
        ws.append([f"task {r}", r, None])
    buf = io.BytesIO()
    wb.save(buf)
    p = parse(buf.getvalue(), XLSX, "plan.xlsx", ocr=None, ocr_budget=0)
    assert [s.anchor for s in p.segments] == ["Plan!A1:C50", "Plan!A51:C60"]


def test_zip_bomb_is_refused_before_parsing() -> None:
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr("word/document.xml", b"\x00" * (8 * 1024 * 1024))  # ratio far above 100
    with pytest.raises(ParseRejected) as e:
        check_zip(buf.getvalue())
    assert e.value.code == "zip_bomb"
    with pytest.raises(ParseRejected) as e:
        parse(buf.getvalue(), DOCX, "bomb.docx", ocr=None, ocr_budget=0)
    assert e.value.code == "zip_bomb"


def test_not_a_zip() -> None:
    with pytest.raises(ParseRejected) as e:
        parse(b"PK nope", XLSX, "x.xlsx", ocr=None, ocr_budget=0)
    assert e.value.code == "corrupt_file"


def test_too_large_and_image_without_ocr() -> None:
    with pytest.raises(ParseRejected) as e:
        parse(b"a" * (MAX_FILE_BYTES + 1), "text/plain", "a.txt", ocr=None, ocr_budget=0)
    assert e.value.code == "too_large"
    with pytest.raises(ParseRejected) as e:
        parse(b"\x89PNG", "image/png", "a.png", ocr=None, ocr_budget=5)
    assert e.value.code == "ocr_unavailable"


def test_image_ocr_through_an_injected_engine() -> None:
    from PIL import Image

    buf = io.BytesIO()
    Image.new("RGB", (20, 10), "white").save(buf, format="PNG")
    p = parse(buf.getvalue(), "image/png", "err.png", ocr=lambda _: "TypeError: x is undefined", ocr_budget=1)
    assert p.ocr_units == 1
    assert p.segments[0].text.startswith("TypeError")
    with pytest.raises(ParseRejected) as e:
        parse(buf.getvalue(), "image/png", "err.png", ocr=lambda _: "x", ocr_budget=0)
    assert e.value.code == "ocr_budget"


def test_isolated_parse_runs_in_a_child_process() -> None:
    p = run_parse(b"hello\nworld", "text/plain", "a.txt", ocr_budget=0, timeout_s=60)
    assert p.segments[0].text == "hello\nworld"
    with pytest.raises(ParseRejected) as e:
        run_parse(b"\x00" * 50, "text/plain", "a.txt", ocr_budget=0, timeout_s=60)
    assert e.value.code == "binary_content"
