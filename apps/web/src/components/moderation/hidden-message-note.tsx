"use client";

import { useState } from "react";
import { EyeOff } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import type { MessageModerationState } from "@/data/community/types";
import { useT } from "@/i18n/provider";
import { messagingApi } from "@/lib/messaging/live-client";

const MAX_NOTE = 500;

/**
 * A message hidden by AI moderation (GL-ADR-070): what its author, a moderator
 * and everyone else see. Messaging already withheld the text from everyone
 * else; the author may ask the moderators for a second look.
 */
export function HiddenMessageNote({
  channelId,
  messageId,
  moderationState,
  redacted,
  own,
}: {
  channelId: string;
  messageId: string;
  moderationState?: MessageModerationState;
  redacted?: boolean;
  own: boolean;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [note, setNote] = useState("");
  const [state, setState] = useState<"idle" | "busy" | "sent" | "failed">("idle");
  if (!moderationState || moderationState === "VISIBLE") return null;
  if (redacted) return <p className="text-sm italic text-glitch-muted">{t("moderation.hidden.others")}</p>;

  async function appeal() {
    setState("busy");
    try {
      await messagingApi.appeal(channelId, messageId, note.trim() || undefined);
      setState("sent");
      setOpen(false);
    } catch {
      setState("failed");
    }
  }

  return (
    <div className="mt-1 max-w-md rounded-lg border border-amber-400/30 bg-amber-400/5 px-2.5 py-1.5 text-xs text-amber-200" data-testid="hidden-message">
      <p className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
        <EyeOff className="size-3.5 shrink-0" aria-hidden />
        <span>{own ? t("moderation.hidden.own") : t("moderation.hidden.moderator")}</span>
        {own && state !== "sent" && !open ? (
          <button type="button" className="font-semibold underline underline-offset-2" onClick={() => setOpen(true)} data-testid="appeal-open">
            {t("moderation.hidden.appeal")}
          </button>
        ) : null}
      </p>
      {open ? (
        <div className="mt-2 space-y-2">
          <Textarea
            value={note}
            rows={2}
            maxLength={MAX_NOTE}
            aria-label={t("moderation.hidden.noteLabel")}
            placeholder={t("moderation.hidden.notePlaceholder")}
            onChange={(e) => setNote(e.target.value)}
          />
          <div className="flex gap-2">
            <Button type="button" size="sm" className="h-7 text-xs" disabled={state === "busy"} onClick={() => void appeal()} data-testid="appeal-send">
              {t("moderation.hidden.send")}
            </Button>
            <Button type="button" size="sm" variant="ghost" className="h-7 text-xs" disabled={state === "busy"} onClick={() => setOpen(false)}>
              {t("common.cancel")}
            </Button>
          </div>
        </div>
      ) : null}
      <p role="status" aria-live="polite">
        {state === "sent" ? t("moderation.hidden.sent") : state === "failed" ? t("moderation.hidden.failed") : null}
      </p>
    </div>
  );
}
