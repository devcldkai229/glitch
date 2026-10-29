"use client";

import { ACTIVITY_FILTERS } from "@/data/home/activity-fixtures";
import { useFeedUiStore } from "@/stores/feed-ui-store";
import { cn } from "@/lib/utils";

export function ActivityFilters() {
  const interestFilter = useFeedUiStore((s) => s.interestFilter);
  const setInterestFilter = useFeedUiStore((s) => s.setInterestFilter);

  return (
    <div
      className="mb-5 flex flex-wrap gap-1.5"
      role="group"
      aria-label="Filter by topic"
    >
      {ACTIVITY_FILTERS.map((f) => {
        const active = interestFilter === f.key;
        return (
          <button
            key={f.label}
            type="button"
            aria-pressed={active}
            onClick={() => setInterestFilter(f.key)}
            className={cn(
              "rounded-full border px-3 py-1 text-xs font-medium transition-colors outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
              active
                ? "border-glitch-accent/50 bg-glitch-accent/15 text-glitch-accent"
                : "border-glitch-border/70 bg-glitch-surface/40 text-glitch-muted hover:border-glitch-border hover:text-glitch-text",
            )}
          >
            {f.label}
          </button>
        );
      })}
    </div>
  );
}
