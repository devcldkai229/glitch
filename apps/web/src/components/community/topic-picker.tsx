"use client";

import Image from "next/image";
import { Check } from "lucide-react";
import { useState } from "react";

import { Input } from "@/components/ui/input";
import { ONBOARDING_TOPICS } from "@/data/onboarding/topics";
import { useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

/** Community allows at most 3 topics (settings.topic_keys); the first is the primary. */
export const MAX_COMMUNITY_TOPICS = 3;

/**
 * Pick up to three topics for a community. The first pick is the primary topic
 * (its artwork becomes the community banner until one is uploaded).
 */
export function TopicPicker({
  value,
  onChange,
  disabled,
}: {
  value: string[];
  onChange: (keys: string[]) => void;
  disabled?: boolean;
}) {
  const t = useT();
  const [q, setQ] = useState("");
  const query = q.trim().toLowerCase();
  const topics = ONBOARDING_TOPICS.filter(
    (topic) => !query || t(`topics.labels.${topic.key}`).toLowerCase().includes(query) || topic.key.includes(query),
  );
  const full = value.length >= MAX_COMMUNITY_TOPICS;

  function toggle(key: string) {
    if (value.includes(key)) onChange(value.filter((k) => k !== key));
    else if (!full) onChange([...value, key]);
  }

  return (
    <div>
      <div className="flex flex-wrap items-center gap-2">
        <Input
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder={t("topicPicker.search")}
          aria-label={t("topicPicker.search")}
          className="h-9 max-w-xs border-glitch-border bg-glitch-surface/60"
          disabled={disabled}
        />
        <span className="text-xs text-glitch-muted" aria-live="polite">
          {t("topicPicker.count", { n: value.length, max: MAX_COMMUNITY_TOPICS })}
        </span>
      </div>
      <ul className="mt-3 grid max-h-72 grid-cols-2 gap-2 overflow-y-auto pr-1 sm:grid-cols-3" role="listbox" aria-multiselectable>
        {topics.map((topic) => {
          const i = value.indexOf(topic.key);
          const selected = i >= 0;
          return (
            <li key={topic.key} role="option" aria-selected={selected}>
              <button
                type="button"
                disabled={disabled || (!selected && full)}
                onClick={() => toggle(topic.key)}
                className={cn(
                  "group relative flex h-16 w-full items-end overflow-hidden rounded-xl p-2 text-left ring-1 transition outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent disabled:cursor-not-allowed disabled:opacity-40",
                  selected ? "ring-2 ring-glitch-accent" : "ring-glitch-border/70 hover:ring-glitch-border",
                )}
              >
                <Image src={topic.imageSrc} alt="" fill sizes="200px" className="object-cover opacity-60 group-hover:opacity-80" />
                <span className="absolute inset-0 bg-linear-to-t from-glitch-bg/95 via-glitch-bg/50 to-transparent" />
                <span className="relative truncate text-[13px] font-medium text-glitch-text">
                  {t(`topics.labels.${topic.key}`)}
                </span>
                {selected ? (
                  <span className="absolute top-1.5 right-1.5 grid size-5 place-items-center rounded-full bg-glitch-accent text-[10px] font-bold text-glitch-bg">
                    {i === 0 ? <Check className="size-3" aria-hidden /> : i + 1}
                  </span>
                ) : null}
              </button>
            </li>
          );
        })}
      </ul>
      <p className="mt-2 text-xs text-glitch-muted">{t("topicPicker.hint")}</p>
    </div>
  );
}
