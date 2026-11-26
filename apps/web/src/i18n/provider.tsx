"use client";

import { useRouter } from "next/navigation";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, useTransition } from "react";

import { DEFAULT_TIME_ZONE, INTL_TAG, type Locale } from "./config";
import { en } from "./messages/en";
import { translate, type Dictionary, type Vars } from "./translate";

type I18nValue = {
  locale: Locale;
  /** IANA zone every date/time is shown in (the account's timezone). */
  timeZone: string;
  t: (key: string, vars?: Vars) => string;
};

const I18nContext = createContext<I18nValue>({
  locale: "en",
  timeZone: DEFAULT_TIME_ZONE,
  t: (key, vars) => translate("en", en, en, key, vars),
});

/** Provides the request's locale and its dictionary (server-chosen, no flash). */
export function I18nProvider({
  locale,
  timeZone = DEFAULT_TIME_ZONE,
  messages,
  children,
}: {
  locale: Locale;
  timeZone?: string;
  messages: Dictionary;
  children: React.ReactNode;
}) {
  useEffect(() => {
    document.documentElement.lang = locale;
    document.documentElement.dataset.tz = timeZone;
  }, [locale, timeZone]);
  const value = useMemo<I18nValue>(
    () => ({ locale, timeZone, t: (key, vars) => translate(locale, messages, en, key, vars) }),
    [locale, timeZone, messages],
  );
  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>;
}

export function useT(): I18nValue["t"] {
  return useContext(I18nContext).t;
}

export function useLocale(): Locale {
  return useContext(I18nContext).locale;
}

export function useTimeZone(): string {
  return useContext(I18nContext).timeZone;
}

/** Locale- and time-zone-aware Intl formatters (dates, numbers, money, relative time). */
export function useFormat() {
  const { locale, timeZone } = useContext(I18nContext);
  return useMemo(() => {
    const tag = INTL_TAG[locale];
    const rtf = new Intl.RelativeTimeFormat(tag, { numeric: "auto" });
    const asDate = (d: Date | string) => (typeof d === "string" ? new Date(d) : d);
    return {
      date: (d: Date | string, opts: Intl.DateTimeFormatOptions = { dateStyle: "medium" }) =>
        new Intl.DateTimeFormat(tag, { timeZone, ...opts }).format(asDate(d)),
      dateTime: (d: Date | string) =>
        new Intl.DateTimeFormat(tag, { dateStyle: "medium", timeStyle: "short", timeZone }).format(asDate(d)),
      time: (d: Date | string) =>
        new Intl.DateTimeFormat(tag, { timeStyle: "short", timeZone }).format(asDate(d)),
      number: (n: number) => new Intl.NumberFormat(tag).format(n),
      /** amountMinor is whole units for zero-decimal currencies (VND). */
      money: (amountMinor: number, currency: string) => {
        const digits = new Intl.NumberFormat(tag, { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2;
        return new Intl.NumberFormat(tag, { style: "currency", currency }).format(amountMinor / 10 ** digits);
      },
      relative: (d: Date | string) => {
        const ms = (typeof d === "string" ? new Date(d) : d).getTime() - Date.now();
        const abs = Math.abs(ms);
        if (abs < 60_000) return rtf.format(Math.round(ms / 1000), "second");
        if (abs < 3_600_000) return rtf.format(Math.round(ms / 60_000), "minute");
        if (abs < 86_400_000) return rtf.format(Math.round(ms / 3_600_000), "hour");
        return rtf.format(Math.round(ms / 86_400_000), "day");
      },
    };
  }, [locale, timeZone]);
}

/**
 * Applies display preferences: language and/or time zone. By default they are
 * saved on the account (Identity PATCH /me, when signed in); pass
 * `save: false` when the caller already saved them (profile editor). Sets the
 * cookies and re-renders server components so every screen switches at once.
 */
export function useSetDisplayPrefs() {
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<string | null>(null);
  const setPrefs = useCallback(
    async (prefs: { locale?: Locale; timezone?: string; save?: boolean }) => {
      setError(null);
      const res = await fetch("/api/locale", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        credentials: "same-origin",
        body: JSON.stringify(prefs),
      }).catch(() => null);
      if (!res || !res.ok) {
        setError("save_failed");
        return false;
      }
      startTransition(() => router.refresh());
      return true;
    },
    [router],
  );
  return { setPrefs, pending, error };
}

/** Switches the language (saved on the account when signed in). */
export function useSetLocale() {
  const { setPrefs, pending, error } = useSetDisplayPrefs();
  const setLocale = useCallback((next: Locale) => setPrefs({ locale: next }), [setPrefs]);
  return { setLocale, pending, error };
}
