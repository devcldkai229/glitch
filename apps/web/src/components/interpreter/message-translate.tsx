"use client";

import { Languages, Loader2, Square, Volume2, X } from "lucide-react";
import Link from "next/link";
import { useCallback } from "react";

import { useShell } from "@/components/app-shell/shell-context";
import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { translateMessage } from "@/lib/interpreter/api";
import { guessLanguage, speak, speakableText, speechSupported, stopSpeaking } from "@/lib/interpreter/speech";
import { cn } from "@/lib/utils";
import { useTranslationStore } from "@/stores/translation-store";

/**
 * Translate / Read aloud for one message (AI-10 §3.3).
 * - Translate: into the language set in the reader's profile (Interpreter
 *   reads it from Identity); Messaging decides whether the reader may read
 *   the message. The translation is labelled AI and never replaces the
 *   original: one click switches back.
 * - Read aloud: the browser's own speech synthesis reads the translation
 *   when one is shown, the original otherwise. Nothing leaves the device.
 */

type Target = { channelId: string; messageId: string; body: string; editedAt?: string | null };

/** Store key: an edit makes a new key, so a stale translation is never shown. */
export const translationKey = (messageId: string, editedAt?: string | null) => `${messageId}:${editedAt ?? ""}`;

export function useMessageTranslate({ channelId, messageId, body, editedAt }: Target) {
  const key = translationKey(messageId, editedAt);
  const entry = useTranslationStore((s) => s.byMessage[key]);
  const speaking = useTranslationStore((s) => s.speaking === key);
  const set = useTranslationStore((s) => s.set);
  const clear = useTranslationStore((s) => s.clear);
  const setSpeaking = useTranslationStore((s) => s.setSpeaking);

  const translate = useCallback(async () => {
    const cur = useTranslationStore.getState().byMessage[key];
    if (cur?.state === "loading") return;
    if (cur?.state === "done") {
      clear(key); // second click hides it again
      return;
    }
    set(key, { state: "loading" });
    try {
      const r = await translateMessage(channelId, messageId);
      set(key, {
        state: "done",
        text: r.translation,
        source: r.source_language,
        target: r.target_language,
        sameLanguage: r.same_language,
        flags: r.quality_flags,
        showOriginal: false,
        version: r.message_version,
      });
    } catch (e) {
      set(key, { state: "error", code: e instanceof BffError ? e.code : "unavailable" });
    }
  }, [channelId, messageId, key, set, clear]);

  const readAloud = useCallback(async () => {
    if (useTranslationStore.getState().speaking === key) {
      stopSpeaking();
      setSpeaking(null);
      return;
    }
    const cur = useTranslationStore.getState().byMessage[key];
    const useTranslation = cur?.state === "done" && !cur.showOriginal && !cur.sameLanguage;
    const text = speakableText(useTranslation ? cur.text : body);
    const lang = useTranslation ? cur.target : guessLanguage(body, cur?.state === "done" ? cur.source : "en");
    if (!text) return;
    setSpeaking(key);
    await speak(text, lang, () => {
      if (useTranslationStore.getState().speaking === key) setSpeaking(null);
    });
  }, [body, key, setSpeaking]);

  return { key, entry, speaking, translate, readAloud, canSpeak: speechSupported() };
}

const TOOL =
  "grid size-7 place-items-center rounded-md text-glitch-muted hover:bg-glitch-surface hover:text-glitch-text focus-visible:outline-2 focus-visible:outline-glitch-accent disabled:opacity-40";

/** The two hover-bar buttons. */
export function MessageTranslateButtons(props: Target & { className?: string }) {
  const t = useT();
  const { entry, speaking, translate, readAloud, canSpeak } = useMessageTranslate(props);
  if (!props.body.trim()) return null;
  const loading = entry?.state === "loading";
  return (
    <>
      <button
        type="button"
        className={cn(TOOL, props.className, entry?.state === "done" && "text-glitch-accent")}
        aria-label={entry?.state === "done" ? t("interpreter.hideTranslation") : t("interpreter.translate")}
        title={entry?.state === "done" ? t("interpreter.hideTranslation") : t("interpreter.translate")}
        aria-busy={loading}
        disabled={loading}
        onClick={() => void translate()}
        data-testid="message-translate"
      >
        {loading ? <Loader2 className="size-3.5 motion-safe:animate-spin" /> : <Languages className="size-3.5" />}
      </button>
      {canSpeak ? (
        <button
          type="button"
          className={cn(TOOL, props.className, speaking && "text-glitch-accent")}
          aria-label={speaking ? t("interpreter.stopReading") : t("interpreter.readAloud")}
          title={speaking ? t("interpreter.stopReading") : t("interpreter.readAloud")}
          aria-pressed={speaking}
          onClick={() => void readAloud()}
          data-testid="message-read-aloud"
        >
          {speaking ? <Square className="size-3" /> : <Volume2 className="size-3.5" />}
        </button>
      ) : null}
    </>
  );
}

const ERROR_KEY: Record<string, string> = {
  language_unsupported: "interpreter.error.language",
  ai_disabled: "interpreter.error.aiDisabled",
  translation_unavailable: "interpreter.error.unavailable",
  rate_limited: "interpreter.error.rateLimited",
  not_found: "interpreter.error.notFound",
  message_too_long: "interpreter.error.tooLong",
};

/** The translation under the message body (or its loading / error state). */
export function MessageTranslation(props: Target) {
  const t = useT();
  const { showNotice } = useShell();
  const { key, entry, speaking, translate, readAloud, canSpeak } = useMessageTranslate(props);
  const toggleOriginal = useTranslationStore((s) => s.toggleOriginal);
  const clear = useTranslationStore((s) => s.clear);
  if (!entry) return null;

  if (entry.state === "loading") {
    return (
      <p className="mt-1 flex items-center gap-1.5 text-xs text-glitch-muted" role="status">
        <Loader2 className="size-3 motion-safe:animate-spin" aria-hidden />
        {t("interpreter.translating")}
      </p>
    );
  }

  if (entry.state === "error") {
    const msgKey = ERROR_KEY[entry.code] ?? "interpreter.error.generic";
    return (
      <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-glitch-muted" role="alert">
        <span>{t(msgKey)}</span>
        {entry.code === "language_unsupported" ? (
          <Link href="/app/profile/edit" className="font-semibold text-glitch-accent hover:underline">
            {t("interpreter.setLanguage")}
          </Link>
        ) : entry.code !== "ai_disabled" && entry.code !== "not_found" ? (
          <button
            type="button"
            className="font-semibold text-glitch-accent hover:underline"
            onClick={() => {
              clear(key);
              void translate();
            }}
          >
            {t("interpreter.retry")}
          </button>
        ) : null}
        <button type="button" className="text-glitch-muted hover:text-glitch-text" onClick={() => clear(key)} aria-label={t("interpreter.dismiss")}>
          <X className="size-3" />
        </button>
      </div>
    );
  }

  if (entry.sameLanguage) {
    return (
      <p className="mt-1 flex items-center gap-2 text-xs text-glitch-muted" role="status">
        {t("interpreter.alreadyInLanguage", { language: t(`interpreter.lang.${entry.target}`) })}
        <button type="button" className="hover:text-glitch-text" onClick={() => clear(key)} aria-label={t("interpreter.dismiss")}>
          <X className="size-3" />
        </button>
      </p>
    );
  }

  const flagged = entry.flags.length > 0;
  return (
    <div
      className="mt-1.5 max-w-prose rounded-lg border border-glitch-accent/25 bg-glitch-accent/[0.06] px-3 py-2"
      lang={entry.showOriginal ? undefined : entry.target}
      data-testid="message-translation"
    >
      <p className="text-[15px] leading-relaxed whitespace-pre-wrap text-glitch-text/95 [overflow-wrap:anywhere]">
        {entry.showOriginal ? props.body : entry.text}
      </p>
      <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-glitch-muted">
        <span className="rounded bg-glitch-accent/15 px-1 font-semibold tracking-wide text-glitch-accent uppercase">
          {t("interpreter.aiLabel")}
        </span>
        <span>
          {t("interpreter.translatedFrom", {
            from: t(`interpreter.lang.${entry.source}`),
            to: t(`interpreter.lang.${entry.target}`),
          })}
        </span>
        <button type="button" className="font-semibold text-glitch-accent hover:underline" onClick={() => toggleOriginal(key)}>
          {entry.showOriginal ? t("interpreter.showTranslation") : t("interpreter.showOriginal")}
        </button>
        {canSpeak ? (
          <button
            type="button"
            className="inline-flex items-center gap-1 font-semibold text-glitch-accent hover:underline"
            onClick={() => void readAloud()}
            aria-pressed={speaking}
          >
            {speaking ? <Square className="size-2.5" aria-hidden /> : <Volume2 className="size-3" aria-hidden />}
            {speaking ? t("interpreter.stopReading") : t("interpreter.readAloud")}
          </button>
        ) : null}
        <button
          type="button"
          className="hover:text-glitch-text"
          onClick={() => {
            void navigator.clipboard.writeText(entry.text);
            showNotice(t("interpreter.copied"), t("interpreter.copiedBody"));
          }}
        >
          {t("interpreter.copy")}
        </button>
        {flagged ? (
          <span className="text-amber-300" title={entry.flags.join(", ")}>
            {t("interpreter.mayBeInaccurate")}
          </span>
        ) : null}
      </div>
    </div>
  );
}
