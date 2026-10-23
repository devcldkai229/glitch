"use client";

import { motion, useReducedMotion } from "motion/react";

import type { ReactionSummary } from "@/data/home/types";
import { useFeedUiStore } from "@/stores/feed-ui-store";
import { cn } from "@/lib/utils";

export function ActivityReactions({
  activityId,
  reactions,
}: {
  activityId: string;
  reactions: ReactionSummary[];
}) {
  const reduced = useReducedMotion();
  const reacted = useFeedUiStore((s) => s.reacted);
  const toggleReaction = useFeedUiStore((s) => s.toggleReaction);

  if (reactions.length === 0) return null;

  return (
    <ul className="flex flex-wrap gap-1.5" aria-label="Reactions">
      {reactions.map((r) => {
        const key = `${activityId}:${r.emoji}`;
        const on = Boolean(reacted[key]);
        const count = r.count + (on ? 1 : 0);
        return (
          <li key={r.emoji}>
            <motion.button
              type="button"
              aria-pressed={on}
              onClick={() => toggleReaction(activityId, r.emoji)}
              whileTap={reduced ? undefined : { scale: 0.92 }}
              className={cn(
                "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs transition-colors outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                on
                  ? "border-glitch-accent/40 bg-glitch-accent/15 text-glitch-text"
                  : "border-glitch-border/60 bg-glitch-surface/50 text-glitch-muted hover:text-glitch-text",
              )}
            >
              <span aria-hidden>{r.emoji}</span>
              <span>{count}</span>
            </motion.button>
          </li>
        );
      })}
    </ul>
  );
}
