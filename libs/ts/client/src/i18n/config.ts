/**
 * Locales of the web app. English is the default and the source of truth for
 * every message key; other locales fall back to English key by key.
 * Leaf module (no imports) so node --test and the proxy can use it.
 */

export const LOCALES = ["en", "vi"] as const;
export type Locale = (typeof LOCALES)[number];
export const DEFAULT_LOCALE: Locale = "en";

/** Cookie that carries the chosen locale (mirrors Identity user_profiles.locale). */
export const LOCALE_COOKIE = "glitch_locale";
export const LOCALE_COOKIE_MAX_AGE = 60 * 60 * 24 * 365;

/** Native names, shown in the language picker. */
export const LOCALE_LABELS: Record<Locale, string> = {
  en: "English",
  vi: "Tiếng Việt",
};

/** BCP 47 tag used for Intl formatting. */
export const INTL_TAG: Record<Locale, string> = {
  en: "en-US",
  vi: "vi-VN",
};

/** Cookie with the account's IANA time zone (Identity user_profiles.timezone). */
export const TZ_COOKIE = "glitch_tz";
/** Used until the account's zone is known (GLITCH's home market). */
export const DEFAULT_TIME_ZONE = "Asia/Ho_Chi_Minh";

/** True for a zone Intl accepts (e.g. "Asia/Ho_Chi_Minh"). */
export function isTimeZone(v: unknown): v is string {
  if (typeof v !== "string" || v.length === 0 || v.length > 64 || !/^[A-Za-z0-9_+\-/]+$/.test(v)) return false;
  try {
    new Intl.DateTimeFormat("en-US", { timeZone: v });
    return true;
  } catch {
    return false;
  }
}

export function isLocale(v: unknown): v is Locale {
  return typeof v === "string" && (LOCALES as readonly string[]).includes(v);
}

/** Maps a stored profile locale ("vi", "vi-VN", "en_US") to a supported one. */
export function normalizeLocale(v: string | null | undefined): Locale {
  const base = (v ?? "").trim().toLowerCase().split(/[-_]/)[0];
  return isLocale(base) ? base : DEFAULT_LOCALE;
}
