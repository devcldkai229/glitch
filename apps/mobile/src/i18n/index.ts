/**
 * Mobile i18n: the shared translate() from @glitch/client with the app's own
 * small dictionaries. The phone's language picks vi or en (English fallback).
 */
import { getLocales } from "expo-localization";
import { translate, type Dictionary, type Vars } from "@glitch/client/i18n/translate";
import type { Locale } from "@glitch/client/i18n/config";
import en from "./en";
import vi from "./vi";

export const locale: Locale = getLocales()[0]?.languageCode === "vi" ? "vi" : "en";
const messages = (locale === "vi" ? vi : en) as unknown as Dictionary;
const fallback = en as unknown as Dictionary;

export function t(key: string, vars?: Vars): string {
  return translate(locale, messages, fallback, key, vars);
}

const timeFmt = new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-US", { hour: "2-digit", minute: "2-digit" });
const dayFmt = new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-US", { day: "numeric", month: "short" });

/** "14:05" today, "12 Dec" before. */
export function shortTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return d.toDateString() === new Date().toDateString() ? timeFmt.format(d) : dayFmt.format(d);
}
