"use client";

import Image from "next/image";
import { Check } from "lucide-react";
import { useMemo, useState } from "react";

import {
  ONBOARDING_TOPICS,
  type TopicCategory,
  type TopicKey,
} from "@/data/onboarding/topics";
import { cn } from "@/lib/utils";
import { Input } from "@/components/ui/input";

const CATEGORY_LABELS: Record<TopicCategory, string> = {
  technology: "Technology & Engineering",
  gaming: "Gaming",
  design: "Design & Creativity",
  entertainment: "Music & Entertainment",
  learning: "Science & Learning",
  lifestyle: "Lifestyle & Community",
  building: "Building & Business",
};

const CATEGORY_ORDER: TopicCategory[] = [
  "technology",
  "gaming",
  "design",
  "entertainment",
  "learning",
  "lifestyle",
  "building",
];

export function TopicListPicker({
  selectedTopicKeys,
  onToggle,
}: {
  selectedTopicKeys: TopicKey[];
  onToggle: (key: TopicKey) => void;
}) {
  const [query, setQuery] = useState("");
  const selected = useMemo(
    () => new Set(selectedTopicKeys),
    [selectedTopicKeys],
  );

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return ONBOARDING_TOPICS;
    return ONBOARDING_TOPICS.filter(
      (t) =>
        t.label.toLowerCase().includes(q) ||
        t.key.toLowerCase().includes(q) ||
        t.category.toLowerCase().includes(q),
    );
  }, [query]);

  const grouped = useMemo(() => {
    return CATEGORY_ORDER.map((category) => ({
      category,
      label: CATEGORY_LABELS[category],
      topics: filtered.filter((t) => t.category === category),
    })).filter((g) => g.topics.length > 0);
  }, [filtered]);

  return (
    <div className="flex h-[min(62vh,36rem)] flex-col gap-3 sm:h-[min(68vh,40rem)]">
      <Input
        type="search"
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        placeholder="Search all topics…"
        aria-label="Search topics"
        className="h-10 border-glitch-border bg-glitch-surface text-glitch-text"
      />

      <div
        className="min-h-0 flex-1 overflow-y-auto rounded-lg border border-glitch-border/50 bg-glitch-surface/40 px-2 py-3 sm:px-3"
        role="listbox"
        aria-label="All interest topics"
        aria-multiselectable
      >
        {grouped.length === 0 ? (
          <p className="px-2 py-6 text-center text-sm text-glitch-muted">
            No topics match “{query.trim()}”.
          </p>
        ) : (
          grouped.map((group) => (
            <section key={group.category} className="mb-5 last:mb-0">
              <h2 className="sticky top-0 z-10 mb-2 bg-glitch-bg/90 px-2 py-1 text-xs font-medium tracking-wide text-glitch-muted backdrop-blur-sm">
                {group.label}
              </h2>
              <ul className="grid gap-1.5 sm:grid-cols-2">
                {group.topics.map((topic) => {
                  const isOn = selected.has(topic.key as TopicKey);
                  return (
                    <li key={topic.key}>
                      <button
                        type="button"
                        role="option"
                        aria-selected={isOn}
                        onClick={() => onToggle(topic.key as TopicKey)}
                        className={cn(
                          "flex w-full items-center gap-3 rounded-md border px-2 py-2 text-left transition-colors",
                          "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                          isOn
                            ? "border-glitch-accent/60 bg-glitch-accent/10"
                            : "border-transparent hover:border-glitch-border hover:bg-glitch-bg/60",
                        )}
                      >
                        <span className="relative size-11 shrink-0 overflow-hidden rounded-sm bg-glitch-bg">
                          <Image
                            src={topic.imageSrc}
                            alt=""
                            fill
                            sizes="44px"
                            className="object-cover"
                          />
                        </span>
                        <span className="min-w-0 flex-1">
                          <span className="block truncate text-sm font-medium text-glitch-text">
                            {topic.label}
                          </span>
                          <span className="block truncate font-mono text-[10px] text-glitch-muted">
                            {topic.key}
                          </span>
                        </span>
                        <span
                          className={cn(
                            "flex size-6 shrink-0 items-center justify-center rounded-full border",
                            isOn
                              ? "border-glitch-accent bg-glitch-accent text-glitch-bg"
                              : "border-glitch-border text-transparent",
                          )}
                          aria-hidden
                        >
                          <Check className="size-3.5 stroke-[3]" />
                        </span>
                      </button>
                    </li>
                  );
                })}
              </ul>
            </section>
          ))
        )}
      </div>
    </div>
  );
}
