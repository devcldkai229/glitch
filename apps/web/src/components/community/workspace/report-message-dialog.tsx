"use client";

import { useState } from "react";
import { Flag, Loader2 } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Textarea } from "@/components/ui/textarea";
import { useShell } from "@/components/app-shell/shell-context";
import { useT } from "@/i18n/provider";
import { MessagingError } from "@/lib/messaging/errors";
import { messagingApi, REPORT_REASONS, type ReportReason } from "@/lib/messaging/live-client";
import { cn } from "@/lib/utils";

const MAX_NOTE = 500;

/**
 * Report a message to the channel's moderators (GL-ADR-056). Messaging checks
 * the reporter can read the channel, refuses one's own message and keeps one
 * report per message and person; the author is never told who reported.
 */
export function ReportMessageDialog({
  open,
  onOpenChange,
  channelId,
  messageId,
  preview,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  channelId: string;
  messageId: string;
  /** A short excerpt of the message, shown for context. */
  preview?: string | null;
}) {
  const t = useT();
  const { showNotice } = useShell();
  const [reason, setReason] = useState<ReportReason | null>(null);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const needsNote = reason === "OTHER" && note.trim() === "";

  function reset(next: boolean) {
    if (!next) {
      setReason(null);
      setNote("");
      setError(null);
    }
    onOpenChange(next);
  }

  async function submit() {
    if (!reason || needsNote) return;
    setBusy(true);
    setError(null);
    try {
      const r = await messagingApi.report(channelId, messageId, reason, note.trim() || undefined);
      showNotice(t("workspace.reportTitle"), r.already_reported ? t("workspace.reportAlready") : t("workspace.reportDone"));
      reset(false);
    } catch (e) {
      const code = e instanceof MessagingError ? e.code : "";
      setError(
        code === "OWN_MESSAGE"
          ? t("workspace.reportOwn")
          : code === "NOT_REPORTABLE" || code === "NOT_FOUND"
            ? t("workspace.reportNotReportable")
            : code === "RATE_LIMITED"
              ? t("workspace.reportLimited")
              : t("workspace.reportFailed"),
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={reset}>
      <DialogContent className="sm:max-w-md" data-testid="report-dialog">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Flag className="size-4 text-rose-400" aria-hidden />
            {t("workspace.reportTitle")}
          </DialogTitle>
          <DialogDescription>{t("workspace.reportBody")}</DialogDescription>
        </DialogHeader>
        {preview ? (
          <blockquote className="line-clamp-3 rounded-lg border-l-2 border-glitch-border bg-glitch-surface/60 px-3 py-2 text-sm text-glitch-muted">
            {preview}
          </blockquote>
        ) : null}
        <div role="radiogroup" aria-label={t("workspace.reportTitle")} className="grid grid-cols-2 gap-2">
          {REPORT_REASONS.map((r) => (
            <button
              key={r}
              type="button"
              role="radio"
              aria-checked={reason === r}
              data-testid={`report-reason-${r}`}
              onClick={() => setReason(r)}
              className={cn(
                "rounded-lg border px-3 py-2 text-left text-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                reason === r
                  ? "border-rose-400/70 bg-rose-500/10 text-glitch-text"
                  : "border-glitch-border bg-glitch-surface/40 text-glitch-muted hover:border-glitch-border hover:text-glitch-text",
              )}
            >
              {t(`workspace.reportReason.${r}`)}
            </button>
          ))}
        </div>
        <label className="grid gap-1.5 text-sm">
          <span className="font-medium">{reason === "OTHER" ? t("workspace.reportNoteRequired") : t("workspace.reportNote")}</span>
          <Textarea
            value={note}
            maxLength={MAX_NOTE}
            rows={3}
            data-testid="report-note"
            placeholder={t("workspace.reportNotePlaceholder")}
            onChange={(e) => setNote(e.target.value)}
          />
          <span className="text-right text-xs text-glitch-muted">
            {note.length}/{MAX_NOTE}
          </span>
        </label>
        {error ? (
          <p role="alert" className="text-sm text-rose-300">
            {error}
          </p>
        ) : null}
        <DialogFooter>
          <Button type="button" variant="ghost" onClick={() => reset(false)}>
            {t("workspace.reportCancel")}
          </Button>
          <Button
            type="button"
            data-testid="report-submit"
            disabled={!reason || needsNote || busy}
            onClick={submit}
            className="bg-rose-500 text-white hover:bg-rose-500/90"
          >
            {busy ? <Loader2 className="mr-1.5 size-4 animate-spin" aria-hidden /> : null}
            {t("workspace.reportSubmit")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
