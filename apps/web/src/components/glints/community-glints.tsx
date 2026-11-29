"use client";

import { useState } from "react";

import { GlintFeed } from "@/components/glints/glint-feed";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

/**
 * Community News (GL-ADR-038): community-origin Glints plus featured channel
 * Glints, and a category filter that merges the Glints of the channels in
 * that category the viewer can read (Community decides which).
 */
export function CommunityGlints({ community }: { community: CommunityWorld }) {
  const t = useT();
  const { can } = useLiveCommunityGate();
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const bundle = useCommunityWorkspaceStore((s) => s.bundles[community.id]) ?? ensureBundle(community.id);
  const categories = [...(bundle.categories ?? [])].filter((c) => !c.archived).sort((a, b) => a.position - b.position);
  const [category, setCategory] = useState<string | null>(null);
  const manage = can("MANAGE_GLINTS") ? { surface: { kind: "community" as const, id: community.id }, canRemove: true } : undefined;

  return (
    <div className="mx-auto w-full max-w-2xl space-y-4 px-4 py-6">
      <header className="space-y-1">
        <h1 className="font-display text-2xl font-semibold text-glitch-text">{t("glints.tabs.news")}</h1>
        <p className="text-sm text-glitch-muted">{community.name}</p>
      </header>
      {categories.length ? (
        <div role="tablist" aria-label={t("glints.tabs.categories")} className="flex flex-wrap gap-1.5">
          {[{ id: null as string | null, name: t("glints.tabs.news") }, ...categories.map((c) => ({ id: c.id as string | null, name: c.name }))].map((c) => (
            <button
              key={c.id ?? "news"}
              type="button"
              role="tab"
              aria-selected={category === c.id}
              onClick={() => setCategory(c.id)}
              className={cn(
                "rounded-full border px-3 py-1 text-sm outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                category === c.id ? "border-glitch-accent bg-glitch-accent/10 text-glitch-text" : "border-glitch-border text-glitch-muted hover:text-glitch-text",
              )}
            >
              {c.name}
            </button>
          ))}
        </div>
      ) : null}
      {category ? (
        <GlintFeed
          key={category}
          surface={`communities/${community.id}/categories/${category}/glints`}
          empty={{ title: t("glints.empty.category"), body: t("glints.empty.categoryBody") }}
          manage={manage}
        />
      ) : (
        <GlintFeed
          surface={`communities/${community.id}/glints`}
          empty={{ title: t("glints.empty.community"), body: t("glints.empty.communityBody") }}
          composer={can("PUBLISH_GLINTS") ? { origin: "COMMUNITY", communityId: community.id } : undefined}
          manage={manage}
        />
      )}
    </div>
  );
}
