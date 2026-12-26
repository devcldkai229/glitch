"use client";

import { useMutation } from "@tanstack/react-query";
import { Loader2, Lock, MessageSquareQuote, Send, X } from "lucide-react";
import { useId, useState } from "react";

import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { askMeeting, type AnswerWire, type CitationWire } from "@/lib/voice-memory/api";
import { clock, splitCitations } from "@/lib/voice-memory/notes";

/** Ask this meeting (AI-11 §9): the answer is private to the asker and cites the transcript. */
export function MeetingAskBox({ sessionId, onAnswer }: { sessionId: string; onAnswer: (a: AnswerWire) => void }) {
  const t = useT();
  const id = useId();
  const [question, setQuestion] = useState("");
  const [includeChat, setIncludeChat] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const ask = useMutation({
    mutationFn: () => askMeeting(sessionId, question.trim(), includeChat),
    onSuccess: (a) => {
      setError(null);
      onAnswer(a);
    },
    onError: (e) => {
      const code = e instanceof BffError ? e.code : "";
      setError(
        code === "rate_limited"
          ? t("meeting.ask.rateLimited")
          : code === "answer_unavailable"
            ? t("meeting.ask.unavailable")
            : t("meeting.error"),
      );
    },
  });
  const can = question.trim().length > 0 && !ask.isPending;
  return (
    <form
      className="space-y-1.5"
      onSubmit={(e) => {
        e.preventDefault();
        if (can) ask.mutate();
      }}
    >
      <div className="flex items-center gap-2">
        <label htmlFor={`${id}-q`} className="sr-only">
          {t("meeting.ask.label")}
        </label>
        <Input
          id={`${id}-q`}
          value={question}
          maxLength={500}
          onChange={(e) => setQuestion(e.target.value)}
          placeholder={t("meeting.ask.placeholder")}
          className="h-8 text-sm"
        />
        <Button type="submit" size="sm" disabled={!can} aria-busy={ask.isPending} aria-label={t("meeting.ask.submit")}>
          {ask.isPending ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : <Send className="size-4" aria-hidden />}
        </Button>
      </div>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-glitch-muted">
        <span className="inline-flex items-center gap-1">
          <Lock className="size-3" aria-hidden />
          {t("meeting.ask.private")}
        </span>
        <label htmlFor={`${id}-chat`} className="inline-flex cursor-pointer items-center gap-1.5">
          <Checkbox id={`${id}-chat`} checked={includeChat} onCheckedChange={(v) => setIncludeChat(Boolean(v))} />
          {t("meeting.ask.includeChat")}
        </label>
      </div>
      {error ? (
        <p className="text-xs text-glitch-warning" role="status">
          {error}
        </p>
      ) : null}
    </form>
  );
}

function citationLabel(c: CitationWire, t: ReturnType<typeof useT>): string {
  switch (c.type) {
    case "segment":
      return `${clock(c.start_ms)} · ${c.speaker}: ${c.text}`;
    case "item":
      return `${clock(c.start_ms)} · ${t(`meeting.kind.${c.kind}`)}`;
    case "window":
      return `${clock(c.start_ms)}–${clock(c.end_ms)}`;
    case "message":
      return `${t("meeting.ask.fromChat")}: ${c.text}`;
  }
}

/** An Ask or Catch-up answer with its citations; abstains say so plainly. */
export function MeetingAnswer({ answer, onClose }: { answer: AnswerWire; onClose?: () => void }) {
  const t = useT();
  return (
    <div className="rounded-lg border border-glitch-border/70 bg-glitch-surface-2/60 p-2.5 text-sm" role="status">
      <div className="mb-1 flex items-center gap-1.5 text-[11px] font-semibold text-glitch-muted">
        <MessageSquareQuote className="size-3.5" aria-hidden />
        {t("meeting.ask.answerTitle")}
        {onClose ? (
          <button
            type="button"
            onClick={onClose}
            aria-label={t("meeting.live.close")}
            className="ml-auto grid size-5 place-items-center rounded text-glitch-muted hover:text-glitch-text"
          >
            <X className="size-3.5" aria-hidden />
          </button>
        ) : null}
      </div>
      {answer.abstained ? (
        <p className="text-glitch-muted">{t("meeting.ask.abstained")}</p>
      ) : (
        <>
          <p className="whitespace-pre-line leading-snug text-glitch-text">
            {splitCitations(answer.answer).map((p, i) =>
              "ref" in p ? (
                <sup key={i} className="mx-0.5 font-semibold text-glitch-accent">
                  {p.ref.slice(1)}
                </sup>
              ) : (
                <span key={i}>{p.text}</span>
              ),
            )}
          </p>
          {answer.citations.length > 0 ? (
            <ol className="mt-1.5 space-y-0.5 text-[11px] text-glitch-muted">
              {answer.citations.map((c) => (
                <li key={c.ref} className="line-clamp-2">
                  <span className="mr-1 font-semibold text-glitch-accent">{c.ref.slice(1)}</span>
                  {citationLabel(c, t)}
                </li>
              ))}
            </ol>
          ) : null}
          <p className="mt-1 text-[10px] text-glitch-muted">{t("meeting.aiGenerated")}</p>
        </>
      )}
    </div>
  );
}
