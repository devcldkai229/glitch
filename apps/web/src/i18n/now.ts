/**
 * t() for code outside React (stores, API clients): uses the language the
 * page is rendered in (<html lang>, set by I18nProvider). On the server or in
 * tests it is English.
 */
import { DEFAULT_TIME_ZONE, isLocale, isTimeZone, type Locale } from "./config.ts";
import { en } from "./messages/en.ts";
import { vi } from "./messages/vi.ts";
import { translate, type Dictionary, type Vars } from "./translate.ts";

const DICTS: Record<Locale, Dictionary> = { en, vi };

export function currentLocale(): Locale {
  const lang = (globalThis as { document?: { documentElement?: { lang?: string } } }).document?.documentElement?.lang;
  return isLocale(lang) ? lang : "en";
}

/** The account time zone the page renders in (<html data-tz>, set by I18nProvider). */
export function currentTimeZone(): string {
  const tz = (globalThis as { document?: { documentElement?: { dataset?: { tz?: string } } } }).document?.documentElement
    ?.dataset?.tz;
  return isTimeZone(tz) ? tz : DEFAULT_TIME_ZONE;
}

export function tNow(key: string, vars?: Vars): string {
  const locale = currentLocale();
  return translate(locale, DICTS[locale], en, key, vars);
}
