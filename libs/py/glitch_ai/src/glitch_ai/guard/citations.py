"""Citation validation in code (foundation §4): the model may only cite refs it was given.

Unknown refs are removed from the text. An answer that is left with no valid
citation, or that contains the abstain sentinel, is reported as an abstain.
"""

from __future__ import annotations

import re
from collections.abc import Collection
from dataclasses import dataclass

ABSTAIN_SENTINEL = "KHÔNG_ĐỦ_BẰNG_CHỨNG"
# [E1] or [E1, E3] / [E1][E2]; tolerate spaces and lower-case e.
_GROUP = re.compile(r"\[\s*([eE]\d+(?:\s*[,;]\s*[eE]\d+)*)\s*\]")
_REF = re.compile(r"[eE](\d+)")
_SPACES = re.compile(r"[ \t]{2,}")
_SPACE_BEFORE_PUNCT = re.compile(r"\s+([.,;:!?])")


@dataclass(frozen=True)
class CitationCheck:
    text: str
    cited: tuple[str, ...]  # valid refs in first-use order
    dropped: int
    abstain: bool


def validate_citations(answer: str, allowed: Collection[str]) -> CitationCheck:
    allowed_set = {a.upper() for a in allowed}
    cited: list[str] = []
    dropped = 0

    def repl(m: re.Match[str]) -> str:
        nonlocal dropped
        keep: list[str] = []
        for n in _REF.findall(m.group(1)):
            ref = f"E{int(n)}"
            if ref in allowed_set:
                if ref not in keep:
                    keep.append(ref)
                if ref not in cited:
                    cited.append(ref)
            else:
                dropped += 1
        return "".join(f"[{r}]" for r in keep)

    text = _GROUP.sub(repl, answer)
    text = _SPACE_BEFORE_PUNCT.sub(r"\1", _SPACES.sub(" ", text)).strip()
    abstain = ABSTAIN_SENTINEL in answer or not cited
    return CitationCheck(text=text, cited=tuple(cited), dropped=dropped, abstain=abstain)


class StreamingCitationFilter:
    """Rewrites citations while streaming: holds back a possibly-open `[…` tail.

    Text is released as soon as it cannot be part of a citation, so the user
    still sees tokens immediately, but an invented ref never reaches the client.
    """

    _MAX_HOLD = 32

    def __init__(self, allowed: Collection[str]) -> None:
        self._allowed = {a.upper() for a in allowed}
        self._buf = ""
        self.cited: list[str] = []
        self.dropped = 0

    def _clean(self, chunk: str) -> str:
        # Unlike validate_citations, keep the chunk's own whitespace.
        return _GROUP.sub(self._keep, chunk)

    def _keep(self, m: re.Match[str]) -> str:
        keep: list[str] = []
        for n in _REF.findall(m.group(1)):
            ref = f"E{int(n)}"
            if ref not in self._allowed:
                self.dropped += 1
                continue
            if ref not in keep:
                keep.append(ref)
            if ref not in self.cited:
                self.cited.append(ref)
        return "".join(f"[{r}]" for r in keep)

    def feed(self, piece: str) -> str:
        self._buf += piece
        cut = self._buf.rfind("[")
        if cut != -1 and "]" not in self._buf[cut:] and len(self._buf) - cut <= self._MAX_HOLD:
            ready, self._buf = self._buf[:cut], self._buf[cut:]
        else:
            ready, self._buf = self._buf, ""
        return self._clean(ready) if ready else ""

    def flush(self) -> str:
        rest, self._buf = self._buf, ""
        return self._clean(rest) if rest else ""
