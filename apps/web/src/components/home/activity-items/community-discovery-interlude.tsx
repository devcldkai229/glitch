"use client";

import Image from "next/image";

import { CommunityBrandBadge } from "@/components/home/community-brand-badge";
import { communityById } from "@/data/home/home-fixtures";
import type {
  CommunityDiscoveryActivity,
  HomeDataset,
} from "@/data/home/types";
import { communityTintClass } from "@/lib/home/community-accent";
import { useFeedUiStore } from "@/stores/feed-ui-store";
import { cn } from "@/lib/utils";

export function CommunityDiscoveryInterlude({
  item,
  dataset,
}: {
  item: CommunityDiscoveryActivity;
  dataset: HomeDataset;
}) {
  const setCommunityPreviewId = useFeedUiStore(
    (s) => s.setCommunityPreviewId,
  );
  const target = communityById(dataset, item.targetCommunityId);
  if (!target) return null;

  return (
    <article
      className={cn(
        "overflow-hidden rounded-2xl border border-dashed border-glitch-border/80 bg-glitch-surface/20",
        communityTintClass(target.accent),
      )}
    >
      <div className="relative h-24 w-full sm:h-28">
        {target.coverImage ? (
          <Image
            src={target.coverImage}
            alt=""
            fill
            sizes="800px"
            className="pointer-events-none object-cover opacity-80"
          />
        ) : (
          <div className="absolute inset-0 bg-glitch-surface" />
        )}
        <div
          className="absolute inset-0 bg-gradient-to-t from-glitch-bg via-glitch-bg/40 to-transparent"
          aria-hidden
        />
      </div>
      <div className="relative -mt-8 flex items-end gap-3 px-4 pb-4">
        <CommunityBrandBadge community={target} size="lg" />
        <div className="min-w-0 flex-1 pb-0.5">
          <p className="text-[0.65rem] tracking-[0.12em] text-glitch-muted">
            WORTH EXPLORING
          </p>
          <h3 className="font-display text-base font-semibold text-glitch-text">
            {target.name}
          </h3>
          <p className="mt-0.5 line-clamp-2 text-xs text-glitch-muted">
            {item.blurb}
          </p>
          <p className="mt-1 text-[0.7rem] text-glitch-muted/80">
            {target.category} · sample recommendation
          </p>
        </div>
        <button
          type="button"
          onClick={() => setCommunityPreviewId(target.id)}
          className="shrink-0 rounded-lg border border-glitch-border bg-glitch-surface/60 px-3 py-1.5 text-xs font-medium text-glitch-text outline-none hover:bg-glitch-surface focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          Explore
        </button>
      </div>
    </article>
  );
}
