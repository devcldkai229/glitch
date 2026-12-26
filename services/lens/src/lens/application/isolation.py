"""Run one parse in a child process with a hard timeout (R5).

The parse role holds no GitHub key and no database handle; the child holds
even less: the bytes, the content type and the file name. A file that hangs a
parser or eats memory costs one killed process, not the worker.
"""

# OCR and numpy load lazily inside the child process (optional extra `ocr`).
# ruff: noqa: PLC0415
from __future__ import annotations

import multiprocessing as mp
from multiprocessing.connection import Connection
from typing import Any

from lens.domain.model import Parsed, ParseRejected

_OCR: Any = None


def _ocr_fn() -> Any:
    """RapidOCR (optional extra `ocr`); None when it is not installed."""
    global _OCR  # noqa: PLW0603 - one model per child process
    if _OCR is None:
        try:
            from rapidocr_onnxruntime import RapidOCR
        except ImportError:
            return None
        _OCR = RapidOCR()
    engine = _OCR

    def run(image: Any) -> str:
        import numpy as np

        result, _ = engine(np.asarray(image))
        return "\n".join(str(line[1]) for line in (result or []))

    return run


def ocr_available() -> bool:
    try:
        import rapidocr_onnxruntime  # noqa: F401
    except ImportError:
        return False
    return True


def _child(conn: Connection, data: bytes, content_type: str, filename: str, ocr_budget: int) -> None:
    from lens.application.parsing import parse

    try:
        parsed = parse(data, content_type, filename, ocr=_ocr_fn(), ocr_budget=ocr_budget)
        conn.send(("ok", parsed))
    except ParseRejected as e:
        conn.send(("rejected", e.code))
    except MemoryError:
        conn.send(("rejected", "too_large"))
    except Exception as e:  # a parser bug must not leak content: send the type only
        conn.send(("rejected", f"parser_error:{type(e).__name__}"[:60]))
    finally:
        conn.close()


def run_parse(data: bytes, content_type: str, filename: str, *, ocr_budget: int, timeout_s: float) -> Parsed:
    """Blocking; call it through asyncio.to_thread. Raises ParseRejected."""
    ctx = mp.get_context("spawn")
    parent, child = ctx.Pipe(duplex=False)
    proc = ctx.Process(target=_child, args=(child, data, content_type, filename, ocr_budget), daemon=True)
    proc.start()
    child.close()
    try:
        if not parent.poll(timeout_s):
            raise ParseRejected("timeout")
        try:
            status, value = parent.recv()
        except EOFError as e:  # the child died (killed, crashed, out of memory)
            raise ParseRejected("parser_crashed") from e
    finally:
        parent.close()
        if proc.is_alive():
            proc.kill()
        proc.join(5)
    if status == "ok":
        if not isinstance(value, Parsed):
            raise ParseRejected("parser_error")
        return value
    raise ParseRejected(str(value))
