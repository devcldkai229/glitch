"use client";

import { useCallback, useSyncExternalStore } from "react";

import { DICT } from "./dict";

export type Locale = "vi" | "en";

// Browser preferences (language, theme), shared by every tab.
const listeners = new Set<() => void>();
function subscribe(fn: () => void) {
  listeners.add(fn);
  window.addEventListener("storage", fn);
  return () => {
    listeners.delete(fn);
    window.removeEventListener("storage", fn);
  };
}

export function usePref(key: "ops.locale" | "ops.theme" | "ops.dense", fallback: string): [string, (v: string) => void] {
  const v = useSyncExternalStore(subscribe, () => localStorage.getItem(key) ?? fallback, () => fallback);
  const set = useCallback(
    (next: string) => {
      localStorage.setItem(key, next);
      for (const fn of listeners) fn();
    },
    [key],
  );
  return [v, set];
}

export type T = (key: string, vars?: Record<string, string | number>) => string;

export function useT(): { t: T; has: (key: string) => boolean; locale: Locale; setLocale: (v: string) => void } {
  const [raw, setLocale] = usePref("ops.locale", "vi");
  const locale: Locale = raw === "en" ? "en" : "vi";
  const t = useCallback<T>(
    (key, vars) => {
      const s = DICT[key]?.[locale === "vi" ? 0 : 1] ?? key;
      return vars ? s.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? String(vars[k]) : m)) : s;
    },
    [locale],
  );
  const has = useCallback((key: string) => key in DICT, []);
  return { t, has, locale, setLocale };
}
