import { cookies, headers } from "next/headers";

import { DEFAULT_LOCALE, DEFAULT_TIME_ZONE, isLocale, isTimeZone, LOCALE_COOKIE, TZ_COOKIE, type Locale } from "./config";
import { en } from "./messages/en";
import { vi } from "./messages/vi";
import { translate, type Dictionary, type Vars } from "./translate";

const DICTIONARIES: Record<Locale, Dictionary> = { en, vi };

export function dictionaryFor(locale: Locale): Dictionary {
  return DICTIONARIES[locale];
}

/**
 * Locale of this request: the cookie (set from the account's saved language
 * at sign-in and by the language picker), else the browser's first
 * supported Accept-Language, else English.
 */
export async function getLocale(): Promise<Locale> {
  const fromCookie = (await cookies()).get(LOCALE_COOKIE)?.value;
  if (isLocale(fromCookie)) return fromCookie;
  const accept = (await headers()).get("accept-language") ?? "";
  for (const part of accept.split(",")) {
    const tag = part.split(";")[0]?.trim().toLowerCase().split("-")[0];
    if (isLocale(tag)) return tag;
  }
  return DEFAULT_LOCALE;
}

/** Time zone of this request: the account's zone (cookie set at sign-in / on save), else the default. */
export async function getTimeZone(): Promise<string> {
  const fromCookie = (await cookies()).get(TZ_COOKIE)?.value;
  return isTimeZone(fromCookie) ? fromCookie : DEFAULT_TIME_ZONE;
}

/** Server-side t() for route handlers and server components. */
export async function getT(): Promise<(key: string, vars?: Vars) => string> {
  const locale = await getLocale();
  const messages = DICTIONARIES[locale];
  return (key, vars) => translate(locale, messages, en, key, vars);
}
