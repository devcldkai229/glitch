"use client";

import { Paperclip, SendHorizontal, Smile } from "lucide-react";

import { Button } from "@/components/ui/button";
import type { ChannelNode } from "@/data/community/types";
import {
  canAttachFiles,
  canPublishAnnouncement,
  canSendInChannel,
} from "@/lib/community/permissions";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function MessageComposer({ channel }: { channel: ChannelNode }) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const draft = useCommunityWorkspaceStore((s) => s.drafts[channel.id] ?? "");
  const setDraft = useCommunityWorkspaceStore((s) => s.setDraft);
  const canSend = canSendInChannel(persona, channel);
  const isAnnounce = channel.channelType === "ANNOUNCEMENT";
  const canAttach = canAttachFiles(persona) && canSend;

  return (
    <footer className="shrink-0 border-t border-glitch-border/70 bg-glitch-bg/90 px-3 py-3 backdrop-blur sm:px-5">
      {isAnnounce && !canPublishAnnouncement(persona) ? (
        <p className="mb-2 text-xs text-glitch-muted">
          Announcement publishing requires MANAGE_MESSAGES.
        </p>
      ) : null}
      <div className="rounded-2xl border border-glitch-border/80 bg-glitch-surface/35 focus-within:border-glitch-accent/40">
        <label className="sr-only" htmlFor={`composer-${channel.id}`}>
          Message draft
        </label>
        <textarea
          id={`composer-${channel.id}`}
          rows={2}
          disabled={!canSend}
          value={draft}
          onChange={(e) => setDraft(channel.id, e.target.value)}
          placeholder={
            canSend
              ? `Message #${channel.name}`
              : channel.state === "ARCHIVED"
                ? "Archived — read only"
                : "You cannot send in this channel"
          }
          className="min-h-[2.75rem] w-full resize-none bg-transparent px-3.5 pt-3 text-[15px] text-glitch-text placeholder:text-glitch-muted focus:outline-none disabled:opacity-50"
        />
        <div className="flex items-center gap-1 px-2 pb-2">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-8 w-8 p-0 text-glitch-muted"
            disabled={!canAttach}
            aria-label="Attach"
            title={
              canAttach
                ? "Attach — local preview only"
                : "ATTACH_FILES not available"
            }
          >
            <Paperclip className="size-4" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-8 w-8 p-0 text-glitch-muted"
            disabled={!canSend}
            aria-label="Emoji"
            title="Emoji — local preview only"
          >
            <Smile className="size-4" />
          </Button>
          <span className="ml-auto mr-2 text-[10px] text-glitch-muted">
            Draft only
          </span>
          <Button
            type="button"
            size="sm"
            disabled={!canSend || !draft.trim()}
            className="h-8 gap-1 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90"
            onClick={() => setDraft(channel.id, "")}
            title="Clears local draft — not published"
          >
            <SendHorizontal className="size-3.5" aria-hidden />
            Send
          </Button>
        </div>
      </div>
    </footer>
  );
}
