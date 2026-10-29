"use client";

import { canAddReactions } from "@/lib/community/permissions";
import { cn } from "@/lib/utils";
import type { SampleReaction } from "@/data/community/types";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

const QUICK = ["👍", "🔥", "👀", "🎉", "❤️"] as const;

export function MessageReactions({
  communityId,
  messageId,
  reactions,
}: {
  communityId: string;
  messageId: string;
  reactions: SampleReaction[];
}) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const toggle = useCommunityWorkspaceStore((s) => s.toggleReaction);
  const allowed = canAddReactions(persona);

  return (
    <div className="mt-2 flex flex-wrap items-center gap-1.5">
      {reactions.map((r) => (
        <button
          key={r.emoji}
          type="button"
          disabled={!allowed}
          onClick={() => toggle(communityId, messageId, r.emoji)}
          className={cn(
            "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs transition",
            r.me
              ? "border-glitch-accent/50 bg-glitch-accent/15 text-glitch-text"
              : "border-glitch-border/70 bg-glitch-surface/40 text-glitch-muted hover:border-glitch-accent/30 hover:text-glitch-text",
            allowed && "motion-safe:active:scale-95",
            !allowed && "cursor-default opacity-80",
          )}
        >
          <span aria-hidden>{r.emoji}</span>
          <span>{r.count}</span>
        </button>
      ))}
      {allowed ? (
        <div className="flex gap-0.5 opacity-0 transition group-hover:opacity-100 group-focus-within:opacity-100">
          {QUICK.filter((e) => !reactions.some((r) => r.emoji === e))
            .slice(0, 3)
            .map((emoji) => (
              <button
                key={emoji}
                type="button"
                className="rounded-full px-1.5 py-0.5 text-xs text-glitch-muted hover:bg-glitch-surface hover:text-glitch-text"
                onClick={() => toggle(communityId, messageId, emoji)}
                aria-label={`React ${emoji}`}
              >
                {emoji}
              </button>
            ))}
        </div>
      ) : null}
    </div>
  );
}
