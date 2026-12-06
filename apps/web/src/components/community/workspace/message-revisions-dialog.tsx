"use client";

import { X } from "lucide-react";
import { useEffect } from "react";

import { Button } from "@/components/ui/button";
import { formatMessageTime } from "@/lib/community/message-layout";
import { isMessagingLive } from "@/lib/messaging/messaging-data-source";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { useT } from "@/i18n/provider";

export function MessageRevisionsDialog({
  communityId,
}: {
  communityId: string;
}) {
  const t = useT();
  const messageId = useCommunityWorkspaceStore((s) => s.revisionsMessageId);
  const setId = useCommunityWorkspaceStore((s) => s.setRevisionsMessageId);
  const bundle = useCommunityWorkspaceStore((s) => s.bundles[communityId]);
  const message = bundle?.messages.find((m) => m.id === messageId);
  const loadRevisions = useCommunityWorkspaceStore((s) => s.live?.loadRevisions);
  const messagingLive = isMessagingLive();

  useEffect(() => {
    if (messageId && loadRevisions) void loadRevisions(communityId, messageId);
  }, [communityId, messageId, loadRevisions]);

  if (!messageId || !message) return null;

  const deleted = message.status === "DELETED";
  const revisions = message.revisions ?? [];

  return (
    <div
      className="fixed inset-0 z-[55] flex items-end justify-center bg-black/60 p-4 sm:items-center"
      role="dialog"
      aria-modal="true"
      aria-labelledby="revisions-title"
      onClick={() => setId(null)}
      onKeyDown={(e) => {
        if (e.key === "Escape") setId(null);
      }}
    >
      <div
        className="max-h-[80vh] w-full max-w-lg overflow-hidden rounded-2xl border border-glitch-border bg-glitch-bg shadow-xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-glitch-border/70 px-4 py-3">
          <h2
            id="revisions-title"
            className="font-display text-sm font-semibold text-glitch-text"
          >
            {t("workspace.editHistory")}
          </h2>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-8 w-8 p-0"
            aria-label="Close revisions"
            onClick={() => setId(null)}
          >
            <X className="size-4" />
          </Button>
        </div>
        <div className="max-h-[60vh] space-y-3 overflow-y-auto px-4 py-3">
          <p className="text-[11px] text-glitch-muted">
            {messagingLive
              ? "Visible to moderators only. Deleted messages keep no history."
              : "Moderation-only preview. Not Messaging Service revision API."}
          </p>
          {deleted ? (
            <div className="rounded-lg border border-glitch-border/60 bg-glitch-surface/30 p-3 text-sm italic text-glitch-muted">
              Current body redacted — message deleted (tombstone keeps seq{" "}
              {message.seq ?? "—"}).
            </div>
          ) : (
            <div className="rounded-lg border border-glitch-border/60 bg-glitch-surface/30 p-3 text-sm text-glitch-text">
              <p className="text-[11px] text-glitch-muted">
                Current · rev {message.contentRevision ?? 1}
              </p>
              <p className="mt-1 whitespace-pre-wrap">{message.body}</p>
            </div>
          )}
          {revisions.length === 0 ? (
            <p className="text-sm text-glitch-muted">
              {messagingLive ? "No earlier versions." : "No prior revisions stored locally."}
            </p>
          ) : (
            [...revisions].reverse().map((r) => (
              <div
                key={`${r.revision}-${r.editedAt}`}
                className="rounded-lg border border-glitch-border/50 p-3 text-sm"
              >
                <p className="text-[11px] text-glitch-muted">
                  Rev {r.revision} · {formatMessageTime(r.editedAt)}
                </p>
                <p className="mt-1 whitespace-pre-wrap text-glitch-text/90">
                  {deleted ? "[redacted — message deleted]" : r.body}
                </p>
              </div>
            ))
          )}
        </div>
      </div>
    </div>
  );
}
