"use client";

import { MessageSquare, MoreHorizontal, Smile } from "lucide-react";

import { Button } from "@/components/ui/button";
import { canAddReactions } from "@/lib/community/permissions";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function MessageHoverActions({
  communityId,
  messageId,
  hasThread,
}: {
  communityId: string;
  messageId: string;
  hasThread?: boolean;
}) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const toggle = useCommunityWorkspaceStore((s) => s.toggleReaction);
  const setThread = useCommunityWorkspaceStore((s) => s.setOpenThreadId);
  const canReact = canAddReactions(persona);

  return (
    <div
      className={cn(
        "absolute -top-3 right-2 z-10 flex items-center gap-0.5 rounded-lg border border-glitch-border/80 bg-glitch-bg/95 p-0.5 opacity-0 shadow-lg backdrop-blur",
        "transition group-hover:opacity-100 group-focus-within:opacity-100",
      )}
    >
      {canReact ? (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-7 w-7 p-0 text-glitch-muted"
          aria-label="Add reaction"
          onClick={() => toggle(communityId, messageId, "👍")}
        >
          <Smile className="size-3.5" />
        </Button>
      ) : null}
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="h-7 w-7 p-0 text-glitch-muted"
        aria-label={hasThread ? "View thread" : "Reply in thread"}
        onClick={() => setThread(messageId)}
      >
        <MessageSquare className="size-3.5" />
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="h-7 w-7 p-0 text-glitch-muted"
        aria-label="More"
        disabled
        title="More actions — Messaging not wired"
      >
        <MoreHorizontal className="size-3.5" />
      </Button>
    </div>
  );
}
