"use client";

import Image from "next/image";
import { useMemo, useState } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  ONBOARDING_TOPICS,
  type TopicCategory,
  type TopicKey,
} from "@/data/onboarding/topics";
import { cn } from "@/lib/utils";
import { useProfileStore } from "@/stores/profile-store";
import { useT } from "@/i18n/provider";

const CATEGORIES: { id: TopicCategory | "all"; label: string }[] = [
  { id: "all", label: "All" },
  { id: "technology", label: "Technology" },
  { id: "gaming", label: "Gaming" },
  { id: "design", label: "Design" },
  { id: "entertainment", label: "Entertainment" },
  { id: "learning", label: "Learning" },
  { id: "lifestyle", label: "Lifestyle" },
  { id: "building", label: "Building" },
];

export function TopicEditor() {
  const t = useT();
  const tr = t;
  const interests = useProfileStore((s) => s.draft.identity.interests);
  const toggleInterestDraft = useProfileStore((s) => s.toggleInterestDraft);
  const commitInterests = useProfileStore((s) => s.commitInterests);
  const discardDraft = useProfileStore((s) => s.discardDraft);
  const saving = useProfileStore((s) => s.saving);
  const [query, setQuery] = useState("");
  const [category, setCategory] = useState<TopicCategory | "all">("all");

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return ONBOARDING_TOPICS.filter((t) => {
      if (category !== "all" && t.category !== category) return false;
      if (!q) return true;
      return (
        tr(`topics.labels.${t.key}`).toLowerCase().includes(q) || t.label.toLowerCase().includes(q) || t.key.toLowerCase().includes(q)
      );
    });
  }, [query, category, tr]);

  return (
    <div className="space-y-6 pb-10">
      <div className="space-y-1">
        <p className="font-display text-lg text-glitch-text">
          {t("profileView.interestsHint")}
        </p>
        <p className="text-sm text-glitch-muted">
          {t("profileView.shape")} {t("profileView.selectedCount", { count: interests.length })}
        </p>
      </div>

      <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
        <Input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={t("profileView.searchTopics")}
          aria-label={t("profileView.searchTopicsLabel")}
          className="sm:max-w-xs"
        />
        <div className="flex flex-wrap gap-1">
          {CATEGORIES.map((c) => (
            <button
              key={c.id}
              type="button"
              onClick={() => setCategory(c.id)}
              className={cn(
                "rounded-full px-3 py-1 text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                category === c.id
                  ? "bg-glitch-accent text-glitch-bg"
                  : "bg-glitch-surface text-glitch-muted hover:text-glitch-text",
              )}
            >
              {t(`topics.categories.${c.id}`)}
            </button>
          ))}
        </div>
      </div>

      {interests.length > 0 ? (
        <ul className="flex flex-wrap gap-2" aria-label={t("profileView.selectedLabel")}>
          {interests.map((key) => {
            const topic = ONBOARDING_TOPICS.find((t) => t.key === key);
            if (!topic) return null;
            return (
              <li key={key}>
                <button
                  type="button"
                  onClick={() => toggleInterestDraft(key as TopicKey)}
                  className="inline-flex items-center gap-2 rounded-full border border-glitch-accent/40 bg-glitch-accent/10 px-3 py-1 text-xs text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
                >
                  {t(`topics.labels.${topic.key}`)}
                  <span aria-hidden>×</span>
                  <span className="sr-only">{t("profileView.remove", { name: t(`topics.labels.${topic.key}`) })}</span>
                </button>
              </li>
            );
          })}
        </ul>
      ) : (
        <p className="text-sm text-glitch-muted">
          {t("profileView.noSelected")}
        </p>
      )}

      <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4">
        {filtered.map((topic) => {
          const selected = interests.includes(topic.key as TopicKey);
          return (
            <li key={topic.key}>
              <button
                type="button"
                aria-pressed={selected}
                onClick={() => toggleInterestDraft(topic.key as TopicKey)}
                className={cn(
                  "group flex w-full flex-col overflow-hidden rounded-lg border text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                  selected
                    ? "border-glitch-accent bg-glitch-accent/10"
                    : "border-glitch-border bg-glitch-surface/40 hover:border-glitch-muted",
                )}
              >
                <div className="relative aspect-[4/3] w-full">
                  <Image
                    src={topic.imageSrc}
                    alt=""
                    fill
                    sizes="160px"
                    className="object-cover"
                    draggable={false}
                  />
                </div>
                <span className="px-2 py-2 text-xs font-medium text-glitch-text">
                  {t(`topics.labels.${topic.key}`)}
                </span>
              </button>
            </li>
          );
        })}
      </ul>

      {filtered.length === 0 ? (
        <p className="text-sm text-glitch-muted">{t("profileView.noMatch")}</p>
      ) : null}

      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          disabled={saving}
          onClick={() => void commitInterests()}
        >
          {saving ? t("profileView.saving") : t("profileView.saveInterests")}
        </Button>
        <Button
          type="button"
          variant="outline"
          disabled={saving}
          onClick={() => discardDraft()}
        >
          {t("profileView.cancel")}
        </Button>
      </div>
    </div>
  );
}
