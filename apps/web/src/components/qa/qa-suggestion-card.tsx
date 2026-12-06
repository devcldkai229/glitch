"use client";

import { Check, Megaphone, Sparkles, ThumbsDown, X } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { promoteSuggestion, resolveQuestion, retractSuggestion, sendFeedback, type QaSuggestionWire } from "@/lib/qa/api";
import { confidencePercent, sourceMessageIds, stripEvidenceRefs } from "@/lib/qa/assistant";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

type Action = "resolve" | "notHelpful" | "promote" | "dismiss";

/**
 * Private suggested answer under the asker's question (AI-3). Only the asker
 * receives it; every action is checked again by Q&A.
 */
export function QaSuggestionCard({ suggestion, onDone }: { suggestion: QaSuggestionWire; onDone: (id: string) => void }) {
  const t = useT();
  const jumpToMessage = useCommunityWorkspaceStore((s) => s.jumpToMessage);
  const [busy, setBusy] = useState<Action | null>(null);
  const sources = sourceMessageIds(suggestion.sources, suggestion.channel_id);
  const canPromote = suggestion.mode === "SUGGEST" && !suggestion.bot_message_id;

  async function run(action: Action) {
    setBusy(action);
    try {
      if (action === "resolve") {
        await sendFeedback(suggestion.id, "HELPFUL");
        // Resolving feeds the knowledge library; refused when AI was turned off since.
        await resolveQuestion(suggestion.message_id).catch(() => undefined);
        toast.success(t("qa.card.thanks"));
      } else if (action === "notHelpful") {
        await sendFeedback(suggestion.id, "NOT_HELPFUL");
        toast(t("qa.reply.voted"));
      } else if (action === "promote") {
        await promoteSuggestion(suggestion.id);
      } else {
        await retractSuggestion(suggestion.id);
      }
      onDone(suggestion.id);
    } catch (e) {
      const code = e instanceof BffError ? e.code : "";
      toast.error(code === "not_public_safe" ? t("qa.card.notPublicSafe") : t("qa.card.failed"));
      setBusy(null);
    }
  }

  return (
    <aside
      aria-label={t("qa.card.title")}
      className="mx-4 mt-1 mb-2 rounded-xl border border-glitch-accent/30 bg-glitch-accent/[0.06] p-3 text-sm sm:mx-5 sm:ml-[68px]"
    >
      <div className="flex items-start justify-between gap-2">
        <p className="flex items-center gap-1.5 text-xs font-semibold text-glitch-accent">
          <Sparkles className="size-3.5" aria-hidden />
          {t("qa.card.title")}
        </p>
        <button
          type="button"
          className="rounded p-0.5 text-glitch-muted hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
          aria-label={t("qa.card.dismiss")}
          disabled={busy !== null}
          onClick={() => void run("dismiss")}
        >
          <X className="size-3.5" aria-hidden />
        </button>
      </div>
      <p className="mt-1.5 whitespace-pre-wrap break-words text-glitch-text">{stripEvidenceRefs(suggestion.answer_md)}</p>
      <div className="mt-2 flex flex-wrap items-center gap-1.5 text-[11px] text-glitch-muted">
        <span className="rounded bg-glitch-surface px-1.5 py-0.5">{t("qa.aiBadge")}</span>
        <span>{t("qa.card.confidence", { value: confidencePercent(suggestion.confidence) })}</span>
        {sources.length ? <span aria-hidden>·</span> : null}
        {sources.map((id, i) => (
          <button
            key={id}
            type="button"
            className="rounded border border-glitch-border/70 px-1.5 py-0.5 hover:border-glitch-accent/50 hover:text-glitch-text"
            onClick={() => jumpToMessage(id)}
          >
            {t("qa.card.source", { n: i + 1 })}
          </button>
        ))}
      </div>
      <div className="mt-2.5 flex flex-wrap gap-1.5">
        <Button type="button" size="sm" className="h-7 gap-1 text-xs" disabled={busy !== null} onClick={() => void run("resolve")}>
          <Check className="size-3.5" aria-hidden />
          {t("qa.card.resolved")}
        </Button>
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-7 gap-1 text-xs"
          disabled={busy !== null}
          onClick={() => void run("notHelpful")}
        >
          <ThumbsDown className="size-3.5" aria-hidden />
          {t("qa.card.notHelpful")}
        </Button>
        {canPromote ? (
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 gap-1 text-xs"
            disabled={busy !== null}
            onClick={() => void run("promote")}
          >
            <Megaphone className="size-3.5" aria-hidden />
            {t("qa.card.promote")}
          </Button>
        ) : null}
      </div>
    </aside>
  );
}
