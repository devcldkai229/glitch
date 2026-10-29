"use client";

import type { ActivityTab } from "@/data/home/types";
import { useFeedUiStore } from "@/stores/feed-ui-store";
import { cn } from "@/lib/utils";

const TABS: { id: ActivityTab; label: string }[] = [
  { id: "highlights", label: "Highlights" },
  { id: "my-communities", label: "My Communities" },
  { id: "discover", label: "Discover" },
];

export function ActivityTabs() {
  const tab = useFeedUiStore((s) => s.tab);
  const setTab = useFeedUiStore((s) => s.setTab);

  return (
    <div
      className="sticky top-0 z-20 -mx-1 mb-4 border-b border-glitch-border/50 bg-glitch-bg/90 px-1 backdrop-blur-md"
      role="tablist"
      aria-label="Activity views"
    >
      <div className="flex gap-1 overflow-x-auto [scrollbar-width:none]">
        {TABS.map((t) => {
          const active = tab === t.id;
          return (
            <button
              key={t.id}
              type="button"
              role="tab"
              id={`activity-tab-${t.id}`}
              aria-selected={active}
              aria-controls={`activity-panel-${t.id}`}
              onClick={() => setTab(t.id)}
              className={cn(
                "relative shrink-0 px-3 py-3 text-sm font-medium transition-colors outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                active
                  ? "text-glitch-text"
                  : "text-glitch-muted hover:text-glitch-text",
              )}
            >
              {t.label}
              {active ? (
                <span
                  aria-hidden
                  className="absolute inset-x-2 bottom-0 h-0.5 rounded-full bg-glitch-accent"
                />
              ) : null}
            </button>
          );
        })}
      </div>
    </div>
  );
}
