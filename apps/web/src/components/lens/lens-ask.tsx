"use client";

import { IconBrandGithub } from "@tabler/icons-react";
import { ExternalLink, FileText, Globe, Loader2, MessageSquare, Send, Square, ThumbsDown, ThumbsUp } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import {
  askLensStream,
  type LensAskDone,
  type LensEvidence,
  type LensFeedbackReason,
  sendLensFeedback,
} from "@/lib/lens/api";
import { splitCitations } from "@/lib/search/sse";
import { cn } from "@/lib/utils";

import { lensErrorKey } from "./lens-errors";

type Phase = "idle" | "streaming" | "done" | "error";
const REASONS: LensFeedbackReason[] = ["INACCURATE", "MISSING_SOURCE", "NOT_USEFUL", "WRONG_CITATION"];

/** Only absolute https links from evidence are rendered as links. */
function safeHref(url: string | null | undefined): string | null {
  if (!url) return null;
  try {
    return new URL(url).protocol === "https:" ? url : null;
  } catch {
    return null;
  }
}

function KindIcon({ kind }: { kind: LensEvidence["kind"] }) {
  const cls = "size-3.5 shrink-0 text-glitch-muted";
  if (kind === "GITHUB") return <IconBrandGithub className={cls} aria-hidden />;
  if (kind === "URL") return <Globe className={cls} aria-hidden />;
  if (kind === "MESSAGE") return <MessageSquare className={cls} aria-hidden />;
  return <FileText className={cls} aria-hidden />;
}

/** Quick Ask (AI-9 D1): streamed answer over the channel's Lens sources, with citations and feedback. */
export function LensAsk({ channelId }: { channelId: string }) {
  const t = useT();
  const [question, setQuestion] = useState("");
  const [phase, setPhase] = useState<Phase>("idle");
  const [text, setText] = useState("");
  const [evidence, setEvidence] = useState<LensEvidence[]>([]);
  const [done, setDone] = useState<LensAskDone | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [askId, setAskId] = useState<string | null>(null);
  const [rated, setRated] = useState<1 | -1 | null>(null);
  const abortRef = useRef<AbortController | null>(null);

  // Leaving the channel or closing the panel unmounts this (the panel is keyed
  // by channel) and stops generation.
  useEffect(() => () => abortRef.current?.abort(), []);

  async function ask() {
    const q = question.trim();
    if (!q || phase === "streaming") return;
    abortRef.current?.abort();
    const ctl = new AbortController();
    abortRef.current = ctl;
    setPhase("streaming");
    setText("");
    setEvidence([]);
    setDone(null);
    setError(null);
    setAskId(null);
    setRated(null);
    try {
      const id = await askLensStream(
        channelId,
        q,
        {
          onEvidence: (items) => setEvidence(items),
          onDelta: (d) => setText((prev) => prev + d),
          onDone: (d) => {
            setDone(d);
            if (d.answer_md !== undefined) setText(d.answer_md);
            if (d.evidence) setEvidence(d.evidence);
            if (d.ask_id) setAskId(d.ask_id);
            setPhase("done");
          },
          onError: (code) => {
            setError(code === "model_unavailable" ? "lens.ask.modelDown" : "lens.ask.failed");
            setPhase("error");
          },
        },
        ctl.signal,
      );
      if (id) setAskId((prev) => prev ?? id);
    } catch (e) {
      if (ctl.signal.aborted) {
        setPhase((p) => (p === "streaming" ? "idle" : p));
        return;
      }
      setError(e instanceof BffError ? lensErrorKey(e.code, e.status) : "lens.ask.failed");
      setPhase("error");
    }
  }

  function stop() {
    abortRef.current?.abort();
    setPhase(text ? "done" : "idle");
  }

  async function rate(rating: 1 | -1, reason?: LensFeedbackReason) {
    if (!askId) return;
    try {
      await sendLensFeedback(askId, rating, reason);
      setRated(rating);
      toast.success(t("lens.ask.feedbackThanks"));
    } catch {
      toast.error(t("lens.ask.feedbackFailed"));
    }
  }

  const status = done?.status;
  const showAnswer = text && status !== "INSUFFICIENT_EVIDENCE" && status !== "REFUSED";
  const refs = new Set(evidence.map((e) => e.ref));

  return (
    <section aria-labelledby="lens-ask-title" className="space-y-3">
      <form
        className="space-y-2"
        onSubmit={(e) => {
          e.preventDefault();
          void ask();
        }}
      >
        <label id="lens-ask-title" htmlFor="lens-question" className="text-xs font-medium text-glitch-muted">
          {t("lens.ask.label")}
        </label>
        <Textarea
          id="lens-question"
          value={question}
          maxLength={2000}
          rows={3}
          placeholder={t("lens.ask.placeholder")}
          onChange={(e) => setQuestion(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
              e.preventDefault();
              void ask();
            }
          }}
          className="resize-none text-sm"
        />
        <div className="flex justify-end gap-2">
          {phase === "streaming" ? (
            <Button type="button" size="sm" variant="outline" onClick={stop}>
              <Square className="size-3.5" aria-hidden />
              {t("lens.ask.stop")}
            </Button>
          ) : (
            <Button type="submit" size="sm" disabled={!question.trim()}>
              <Send className="size-3.5" aria-hidden />
              {t("lens.ask.submit")}
            </Button>
          )}
        </div>
      </form>

      <div aria-live="polite" className="space-y-3">
        {phase === "streaming" && !text ? (
          <p className="flex items-center gap-2 text-xs text-glitch-muted">
            <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" aria-hidden />
            {t("lens.ask.thinking")}
          </p>
        ) : null}
        {error ? <p className="rounded-lg bg-glitch-surface/60 px-3 py-2 text-xs text-glitch-text">{t(error)}</p> : null}
        {status === "INSUFFICIENT_EVIDENCE" ? (
          <p className="rounded-lg bg-glitch-surface/60 px-3 py-2 text-xs text-glitch-text">{t("lens.ask.insufficient")}</p>
        ) : null}
        {status === "REFUSED" ? (
          <p className="rounded-lg bg-glitch-surface/60 px-3 py-2 text-xs text-glitch-text">{t("lens.ask.refused")}</p>
        ) : null}
        {showAnswer ? (
          <div className="rounded-xl border border-glitch-border/60 bg-glitch-surface/30 p-3">
            <p className="text-sm leading-relaxed whitespace-pre-wrap text-glitch-text">
              {splitCitations(text).map((part, i) =>
                part.kind === "text" ? (
                  <span key={i}>{part.text}</span>
                ) : refs.has(part.ref) ? (
                  <a
                    key={i}
                    href={`#lens-ev-${part.ref}`}
                    aria-label={t("lens.ask.cite", { ref: part.ref })}
                    className="mx-0.5 inline-flex items-center rounded bg-glitch-accent/15 px-1 align-baseline text-[10px] font-semibold text-glitch-accent hover:bg-glitch-accent/25 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
                  >
                    {part.ref}
                  </a>
                ) : null,
              )}
            </p>
            {done?.model_scope ? (
              <p className="mt-2 text-[10px] text-glitch-muted">
                {t(`lens.ask.scope.${done.model_scope}`)} · {t("lens.ask.byModel")}
              </p>
            ) : null}
            {done?.limitations ? <p className="mt-1 text-[10px] text-glitch-muted">{done.limitations}</p> : null}
          </div>
        ) : null}

        {evidence.length > 0 && (phase === "done" || phase === "streaming") ? (
          <div>
            <h3 className="mb-1.5 text-[11px] font-semibold tracking-[0.06em] text-glitch-muted uppercase">
              {t("lens.ask.evidence")}
            </h3>
            <ol className="space-y-1">
              {evidence.map((e) => {
                const href = safeHref(e.url);
                const label = e.kind === "MESSAGE" ? t("lens.kind.MESSAGE") : e.title || t(`lens.kind.${e.kind}`);
                return (
                  <li
                    key={e.ref}
                    id={`lens-ev-${e.ref}`}
                    className="flex items-center gap-2 rounded-lg px-1.5 py-1 text-xs target:bg-glitch-accent/10"
                  >
                    <span className="w-6 shrink-0 font-semibold text-glitch-accent">{e.ref}</span>
                    <KindIcon kind={e.kind} />
                    {href ? (
                      <a
                        href={href}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="inline-flex min-w-0 items-center gap-1 text-glitch-text hover:underline"
                      >
                        <span className="truncate">{label}</span>
                        <ExternalLink className="size-3 shrink-0" aria-hidden />
                      </a>
                    ) : (
                      <span className="min-w-0 truncate text-glitch-text">{label}</span>
                    )}
                    {e.anchor ? <span className="shrink-0 text-glitch-muted">{e.anchor}</span> : null}
                    {e.sensitivity === "PRIVATE" ? (
                      <span className="ml-auto shrink-0 text-[10px] text-glitch-muted">{t("lens.private")}</span>
                    ) : null}
                  </li>
                );
              })}
            </ol>
          </div>
        ) : null}

        {phase === "done" && askId && status ? (
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="text-[11px] text-glitch-muted">{t("lens.ask.feedbackAsk")}</span>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              aria-label={t("lens.ask.feedbackUp")}
              aria-pressed={rated === 1}
              className={cn("h-7 w-7 p-0", rated === 1 && "text-glitch-accent")}
              onClick={() => void rate(1)}
            >
              <ThumbsUp className="size-3.5" aria-hidden />
            </Button>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              aria-label={t("lens.ask.feedbackDown")}
              aria-pressed={rated === -1}
              className={cn("h-7 w-7 p-0", rated === -1 && "text-glitch-accent")}
              onClick={() => setRated(-1)}
            >
              <ThumbsDown className="size-3.5" aria-hidden />
            </Button>
            {rated === -1 ? (
              <select
                aria-label={t("lens.ask.feedbackWhy")}
                defaultValue=""
                className="h-7 rounded-md border border-glitch-border bg-glitch-bg px-2 text-[11px] text-glitch-text"
                onChange={(e) => {
                  const r = e.target.value as LensFeedbackReason;
                  if (REASONS.includes(r)) void rate(-1, r);
                }}
              >
                <option value="" disabled>
                  {t("lens.ask.feedbackWhy")}
                </option>
                {REASONS.map((r) => (
                  <option key={r} value={r}>
                    {t(`lens.ask.reason.${r}`)}
                  </option>
                ))}
              </select>
            ) : null}
          </div>
        ) : null}
      </div>
    </section>
  );
}
