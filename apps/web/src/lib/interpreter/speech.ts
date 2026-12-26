/**
 * Read aloud (AI-10 §3.3) with the browser's own speech synthesis: free,
 * local, no audio leaves the device and no server TTS. A voice for the
 * language is preferred; without one the browser's default voice reads it.
 * Leaf module (no imports) so node --test runs it directly.
 */

const VI_MARKS = /[ăâđêôơưạảấầẩẫậắằẳẵặẹẻẽếềểễệỉịọỏốồổỗộớờởỡợụủứừửữựỳỵỷỹ]/i;

/** "vi" when the text carries Vietnamese diacritics, else the fallback. */
export function guessLanguage(text: string, fallback = "en"): string {
  return VI_MARKS.test(text) ? "vi" : fallback;
}

export const BCP47: Record<string, string> = { vi: "vi-VN", en: "en-US" };

/** Mentions, links and markdown marks read badly aloud: say what they are. */
export function speakableText(text: string, mentionName: (id: string) => string | undefined = () => undefined): string {
  return text
    .replace(/<@([0-9a-fA-F-]{36})>/g, (_, id: string) => mentionName(id) ?? "")
    .replace(/https?:\/\/\S+/g, "")
    .replace(/[*_~`>#|]+/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

export type VoiceLike = { lang: string; localService?: boolean; default?: boolean };

/** Best voice for a language: exact locale, then same language, local first. */
export function pickVoice<V extends VoiceLike>(voices: readonly V[], lang: string): V | null {
  const tag = (BCP47[lang] ?? lang).toLowerCase();
  const base = tag.split("-")[0];
  const rank = (v: V) => {
    const l = v.lang.toLowerCase().replace("_", "-");
    if (l === tag) return 0;
    if (l.split("-")[0] === base) return 1;
    return 9;
  };
  const sorted = voices
    .filter((v) => rank(v) < 9)
    .sort((a, b) => rank(a) - rank(b) || Number(Boolean(b.localService)) - Number(Boolean(a.localService)));
  return sorted[0] ?? null;
}

export function speechSupported(): boolean {
  return typeof window !== "undefined" && "speechSynthesis" in window && "SpeechSynthesisUtterance" in window;
}

function voices(): Promise<SpeechSynthesisVoice[]> {
  const now = window.speechSynthesis.getVoices();
  if (now.length > 0) return Promise.resolve(now);
  return new Promise((resolve) => {
    const done = () => resolve(window.speechSynthesis.getVoices());
    window.speechSynthesis.addEventListener("voiceschanged", done, { once: true });
    setTimeout(done, 800);
  });
}

/**
 * Speak one text; resolves when it finished or was stopped. Starting a new
 * one stops the previous (one reader at a time). Returns false when the
 * browser has no voice at all for the language (it still reads with the
 * default voice).
 */
export async function speak(text: string, lang: string, onEnd?: () => void): Promise<boolean> {
  if (!speechSupported() || !text) return false;
  const synth = window.speechSynthesis;
  synth.cancel();
  const u = new SpeechSynthesisUtterance(text);
  u.lang = BCP47[lang] ?? lang;
  const voice = pickVoice(await voices(), lang);
  if (voice) u.voice = voice;
  u.rate = 1;
  u.onend = () => onEnd?.();
  u.onerror = () => onEnd?.();
  synth.speak(u);
  return voice !== null;
}

export function stopSpeaking(): void {
  if (speechSupported()) window.speechSynthesis.cancel();
}
