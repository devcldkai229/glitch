"use client";

import { useQuery } from "@tanstack/react-query";
import { Bot, ThumbsDown, ThumbsUp, Undo2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { useT } from "@/i18n/provider";
import { retractSuggestion, sendFeedback, suggestionForQuestion, type QaVerdict } from "@/lib/qa/api";
import { cn } from "@/lib/utils";

/** Avatar of GLITCH Assistant (no profile, no cosmetics). */
export function AssistantAvatar({ size = 40, className }: { size?: number; className?: string }) {
  return (
    <span
      aria-hidden
      style={{ width: size, height: size }}
      className={cn(
        "grid shrink-0 place-items-center rounded-full bg-glitch-accent/15 text-glitch-accent ring-1 ring-glitch-accent/30",
        className,
      )}
    >
      <Bot className="size-1/2" />
    </span>
  );
}

/**
 * Feedback and "remove" under a public assistant reply. The reply's
 * suggestion is found from the question it answers; Q&A decides who may
 * retract (the asker or MANAGE_MESSAGES) — the button only hides the noise.
 */
export function AssistantReplyActions({ questionId }: { questionId: string | undefined }) {
  const t = useT();
  const can = useMessagingCan();
  const [voted, setVoted] = useState<QaVerdict | null>(null);
  const [busy, setBusy] = useState(false);
  const q = useQuery({
    queryKey: ["qa", "suggestion", questionId],
    queryFn: () => suggestionForQuestion(questionId!),
    enabled: Boolean(questionId),
    retry: false,
    staleTime: 5 * 60_000,
  });
  const s = q.data;
  if (!s || s.state === "RETRACTED") return null;
  const canRetract = s.is_asker || can("MANAGE_MESSAGES");

  async function vote(verdict: QaVerdict) {
    if (!s) return;
    setBusy(true);
    try {
      await sendFeedback(s.id, verdict);
      setVoted(verdict);
      toast(t("qa.reply.voted"));
    } catch {
      toast.error(t("qa.card.failed"));
    } finally {
      setBusy(false);
    }
  }

  async function retract() {
    if (!s) return;
    setBusy(true);
    try {
      await retractSuggestion(s.id);
      toast(t("qa.reply.retracted"));
      void q.refetch();
    } catch {
      toast.error(t("qa.card.failed"));
    } finally {
      setBusy(false);
    }
  }

  const btn =
    "inline-flex items-center gap-1 rounded-md border border-glitch-border/70 px-1.5 py-0.5 text-[11px] text-glitch-muted hover:border-glitch-accent/40 hover:text-glitch-text disabled:opacity-50";
  return (
    <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
      <button type="button" className={cn(btn, voted === "HELPFUL" && "border-glitch-accent/60 text-glitch-accent")}
        disabled={busy} aria-pressed={voted === "HELPFUL"} onClick={() => void vote("HELPFUL")}>
        <ThumbsUp className="size-3" aria-hidden />
        {t("qa.reply.helpful")}
      </button>
      <button type="button" className={cn(btn, voted === "WRONG" && "border-glitch-danger/60 text-glitch-danger")}
        disabled={busy} aria-pressed={voted === "WRONG"} onClick={() => void vote("WRONG")}>
        <ThumbsDown className="size-3" aria-hidden />
        {t("qa.reply.wrong")}
      </button>
      {canRetract ? (
        <button type="button" className={btn} disabled={busy} onClick={() => void retract()}>
          <Undo2 className="size-3" aria-hidden />
          {t("qa.reply.retract")}
        </button>
      ) : null}
    </div>
  );
}
