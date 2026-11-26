"use client";

import { Check, Laptop, Moon, Sun } from "lucide-react";
import { useTheme } from "next-themes";
import { useSyncExternalStore } from "react";
import { toast } from "sonner";

import { LOCALE_LABELS, LOCALES, type Locale } from "@/i18n/config";
import { useLocale, useSetLocale, useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";
import { useProfileStore } from "@/stores/profile-store";

const THEMES = [
  { value: "dark", icon: Moon, label: "settings.appearance.themeDark" },
  { value: "light", icon: Sun, label: "settings.appearance.themeLight" },
  { value: "system", icon: Laptop, label: "settings.appearance.themeSystem" },
] as const;

const noop = () => () => {};

/** Theme (stored on this device) and language (stored on the account). */
export function AppearancePanel() {
  const t = useT();
  const locale = useLocale();
  const { theme, setTheme } = useTheme();
  const mounted = useSyncExternalStore(noop, () => true, () => false);
  const { setLocale, pending } = useSetLocale();

  async function pick(next: Locale) {
    if (next === locale || pending) return;
    const ok = await setLocale(next);
    // Keep the profile editor in step with the account (one language setting).
    if (ok) useProfileStore.getState().applySavedIdentity({ locale: next });
    if (ok) toast.success(t("settings.appearance.languageSaved"));
    else toast.error(t("settings.appearance.languageFailed"));
  }

  return (
    <div className="space-y-8">
      <p className="text-sm text-glitch-muted">{t("settings.appearance.subtitle")}</p>

      <section aria-labelledby="theme-heading" className="space-y-3">
        <h2 id="theme-heading" className="font-display text-base font-semibold text-glitch-text">
          {t("settings.appearance.theme")}
        </h2>
        <div role="radiogroup" aria-labelledby="theme-heading" className="grid gap-3 sm:grid-cols-3">
          {THEMES.map(({ value, icon: Icon, label }) => {
            const active = mounted && theme === value;
            return (
              <button
                key={value}
                type="button"
                role="radio"
                aria-checked={active}
                onClick={() => setTheme(value)}
                className={cn(
                  "group flex flex-col gap-3 rounded-xl border p-3 text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                  active ? "border-glitch-accent bg-glitch-surface" : "border-glitch-border hover:bg-glitch-surface/60",
                )}
              >
                <ThemeSwatch kind={value} />
                <span className="flex items-center gap-2 text-sm font-medium text-glitch-text">
                  <Icon className="size-4" aria-hidden />
                  {t(label)}
                  {active ? <Check className="ml-auto size-4 text-glitch-accent" aria-hidden /> : null}
                </span>
              </button>
            );
          })}
        </div>
      </section>

      <section aria-labelledby="language-heading" className="space-y-3">
        <div>
          <h2 id="language-heading" className="font-display text-base font-semibold text-glitch-text">
            {t("settings.appearance.language")}
          </h2>
          <p className="mt-1 text-sm text-glitch-muted">{t("settings.appearance.languageHint")}</p>
        </div>
        <div role="radiogroup" aria-labelledby="language-heading" className="grid gap-2 sm:max-w-md">
          {LOCALES.map((l) => {
            const active = l === locale;
            return (
              <button
                key={l}
                type="button"
                role="radio"
                aria-checked={active}
                lang={l}
                disabled={pending}
                onClick={() => void pick(l)}
                className={cn(
                  "flex items-center justify-between rounded-lg border px-4 py-3 text-left text-sm transition-colors outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent disabled:opacity-60",
                  active ? "border-glitch-accent bg-glitch-surface font-medium text-glitch-text" : "border-glitch-border text-glitch-text hover:bg-glitch-surface/60",
                )}
              >
                <span>{LOCALE_LABELS[l]}</span>
                {active ? <Check className="size-4 text-glitch-accent" aria-hidden /> : null}
              </button>
            );
          })}
        </div>
      </section>
    </div>
  );
}

/** A tiny mock window in the theme's colours (not the live tokens). */
function ThemeSwatch({ kind }: { kind: "dark" | "light" | "system" }) {
  const pane = (dark: boolean) => (
    <div className={cn("flex h-16 flex-1 flex-col gap-1.5 p-2", dark ? "bg-zinc-900" : "bg-zinc-100")}>
      <div className={cn("h-2 w-1/2 rounded", dark ? "bg-zinc-700" : "bg-zinc-300")} />
      <div className={cn("h-2 w-3/4 rounded", dark ? "bg-zinc-800" : "bg-zinc-200")} />
      <div className="mt-auto h-2 w-1/3 rounded bg-violet-500/80" />
    </div>
  );
  return (
    <div className="flex overflow-hidden rounded-lg ring-1 ring-glitch-border" aria-hidden>
      {kind === "system" ? (
        <>
          {pane(true)}
          {pane(false)}
        </>
      ) : (
        pane(kind === "dark")
      )}
    </div>
  );
}
