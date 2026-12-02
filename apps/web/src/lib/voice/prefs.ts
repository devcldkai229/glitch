/**
 * Per-device voice preferences (input mode, push-to-talk key, devices, audio
 * processing). A convenience only: kept in localStorage, every access is
 * guarded, and the defaults work when storage is unavailable.
 */

export type InputMode = "vad" | "ptt";
/** Screen share encoding: sharp text (1080p, 15 fps) or smooth motion (720p, 30 fps). */
export type ScreenPreset = "text" | "motion";

export type VoicePrefs = {
  inputMode: InputMode;
  /** KeyboardEvent.code ("KeyV") or "Mouse4"/"Mouse5". */
  pttKey: string;
  /** Delay before the mic closes after the key is released. */
  pttReleaseMs: number;
  inputDeviceId: string | null;
  outputDeviceId: string | null;
  noiseSuppression: boolean;
  echoCancellation: boolean;
  autoGainControl: boolean;
  /** Join/leave/mute cues. */
  sounds: boolean;
  cameraDeviceId: string | null;
  screenPreset: ScreenPreset;
  /** Share the tab/system audio with the screen when the browser offers it. */
  screenAudio: boolean;
};

export const DEFAULT_PREFS: VoicePrefs = {
  inputMode: "vad",
  pttKey: "KeyV",
  pttReleaseMs: 150,
  inputDeviceId: null,
  outputDeviceId: null,
  noiseSuppression: true,
  echoCancellation: true,
  autoGainControl: true,
  sounds: true,
  cameraDeviceId: null,
  screenPreset: "text",
  screenAudio: true,
};

const KEY = "glitch.voice.prefs.v1";
const PTT_KEY = /^(Key[A-Z]|Digit\d|F\d{1,2}|Numpad\d|Space|Backquote|Mouse[345]|(Control|Shift|Alt)(Left|Right)|CapsLock|Tab)$/;

/** Merge stored JSON over the defaults, dropping fields of the wrong type. */
export function parsePrefs(raw: string | null): VoicePrefs {
  if (!raw) return { ...DEFAULT_PREFS };
  let v: unknown;
  try {
    v = JSON.parse(raw);
  } catch {
    return { ...DEFAULT_PREFS };
  }
  if (!v || typeof v !== "object") return { ...DEFAULT_PREFS };
  const o = v as Record<string, unknown>;
  const out: VoicePrefs = { ...DEFAULT_PREFS };
  if (o.inputMode === "vad" || o.inputMode === "ptt") out.inputMode = o.inputMode;
  if (typeof o.pttKey === "string" && isValidPttKey(o.pttKey)) out.pttKey = o.pttKey;
  if (typeof o.pttReleaseMs === "number" && o.pttReleaseMs >= 0 && o.pttReleaseMs <= 2000) {
    out.pttReleaseMs = Math.round(o.pttReleaseMs);
  }
  if (typeof o.inputDeviceId === "string" && o.inputDeviceId.length <= 256) out.inputDeviceId = o.inputDeviceId;
  if (typeof o.outputDeviceId === "string" && o.outputDeviceId.length <= 256) out.outputDeviceId = o.outputDeviceId;
  if (typeof o.cameraDeviceId === "string" && o.cameraDeviceId.length <= 256) out.cameraDeviceId = o.cameraDeviceId;
  if (o.screenPreset === "text" || o.screenPreset === "motion") out.screenPreset = o.screenPreset;
  for (const k of ["noiseSuppression", "echoCancellation", "autoGainControl", "sounds", "screenAudio"] as const) {
    if (typeof o[k] === "boolean") out[k] = o[k];
  }
  return out;
}

export function isValidPttKey(code: string): boolean {
  return PTT_KEY.test(code);
}

export function loadPrefs(): VoicePrefs {
  try {
    return parsePrefs(window.localStorage.getItem(KEY));
  } catch {
    return { ...DEFAULT_PREFS };
  }
}

export function savePrefs(p: VoicePrefs): void {
  try {
    window.localStorage.setItem(KEY, JSON.stringify(p));
  } catch {
    /* storage unavailable: the choice lasts for this tab only */
  }
}

/** True when a key event comes from a field where typing must not trigger push-to-talk. */
export function isTypingTarget(t: EventTarget | null): boolean {
  if (!t || typeof (t as { tagName?: unknown }).tagName !== "string") return false;
  const el = t as unknown as { tagName: string; isContentEditable?: boolean };
  const tag = el.tagName;
  return tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || el.isContentEditable === true;
}

/** Mouse button → PTT code: middle, back and forward only (left/right clicks never trigger). */
export function mouseCode(button: number): string | null {
  return button === 1 ? "Mouse3" : button === 3 ? "Mouse4" : button === 4 ? "Mouse5" : null;
}
