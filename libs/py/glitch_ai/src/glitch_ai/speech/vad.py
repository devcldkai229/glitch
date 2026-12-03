"""Energy voice-activity detection for one microphone track (AI-10 §5.2).

16 kHz mono int16 frames in, utterances (float32, -1..1) out. The threshold
follows the track's own noise floor, so a quiet room and a noisy one both
work without tuning. Pre-roll keeps the first syllable; hangover keeps short
pauses inside one utterance; an utterance is cut at `max_s` so captions keep
flowing during a monologue.
"""

from __future__ import annotations

from collections import deque
from dataclasses import dataclass

import numpy as np
import numpy.typing as npt

RATE = 16_000


@dataclass(frozen=True)
class Utterance:
    audio: npt.NDArray[np.float32]
    start_s: float  # offset in this track's audio clock
    end_s: float


class EnergyVad:
    def __init__(
        self,
        *,
        preroll_s: float = 0.3,
        hangover_s: float = 0.6,
        min_voiced_s: float = 0.25,
        max_s: float = 15.0,
        margin_db: float = 10.0,
        floor_dbfs: float = -50.0,
    ) -> None:
        self.preroll_s, self.hangover_s, self.min_voiced_s, self.max_s = preroll_s, hangover_s, min_voiced_s, max_s
        self.margin_db, self.floor_dbfs = margin_db, floor_dbfs
        self._noise_db = -60.0
        self._pre: deque[npt.NDArray[np.int16]] = deque()
        self._pre_len = 0
        self._buf: list[npt.NDArray[np.int16]] = []
        self._buf_len = 0
        self._silence = 0
        self._voiced_run = 0
        self._voiced = 0  # voiced samples in the current utterance
        self._clock = 0  # samples seen
        self._start = 0

    def reset(self) -> None:
        self._pre.clear()
        self._pre_len = 0
        self._buf = []
        self._buf_len = 0
        self._silence = 0
        self._voiced_run = 0
        self._voiced = 0

    @staticmethod
    def _dbfs(frame: npt.NDArray[np.int16]) -> float:
        if frame.size == 0:
            return -120.0
        rms = float(np.sqrt(np.mean(np.square(frame.astype(np.float32) / 32768.0))))
        return 20.0 * float(np.log10(max(rms, 1e-6)))

    def _emit(self) -> Utterance | None:
        audio = np.concatenate(self._buf) if self._buf else np.zeros(0, dtype=np.int16)
        start, voiced = self._start, self._voiced
        self._buf, self._buf_len, self._silence, self._voiced_run, self._voiced = [], 0, 0, 0, 0
        if voiced / RATE < self.min_voiced_s:  # a click or a cough, not speech
            return None
        return Utterance(
            audio=(audio.astype(np.float32) / 32768.0), start_s=start / RATE, end_s=(start + audio.size) / RATE
        )

    def feed(self, frame: npt.NDArray[np.int16]) -> list[Utterance]:
        out: list[Utterance] = []
        n = int(frame.size)
        level = self._dbfs(frame)
        threshold = max(self._noise_db + self.margin_db, self.floor_dbfs)
        voiced = level > threshold
        if not voiced:  # the floor learns only from non-speech
            self._noise_db = 0.95 * self._noise_db + 0.05 * level
        else:
            self._noise_db = min(self._noise_db + 0.01, level)
        if self._buf:
            self._buf.append(frame)
            self._buf_len += n
            self._silence = 0 if voiced else self._silence + n
            self._voiced += n if voiced else 0
            if self._silence >= self.hangover_s * RATE or self._buf_len >= self.max_s * RATE:
                u = self._emit()
                if u is not None:
                    out.append(u)
        else:
            self._voiced_run = self._voiced_run + n if voiced else 0
            self._pre.append(frame)
            self._pre_len += n
            while self._pre and self._pre_len - self._pre[0].size >= self.preroll_s * RATE:
                self._pre_len -= self._pre.popleft().size
            if self._voiced_run >= 0.03 * RATE:  # 30 ms of voice starts an utterance
                self._buf = list(self._pre)
                self._buf_len = self._pre_len
                self._voiced = self._voiced_run
                self._start = self._clock + n - self._pre_len
                self._pre.clear()
                self._pre_len = 0
                self._silence = 0
        self._clock += n
        return out

    def flush(self) -> Utterance | None:
        return self._emit() if self._buf else None
