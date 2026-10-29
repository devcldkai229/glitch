"use client";

import Image from "next/image";

import { CommunityBrandBadge } from "@/components/home/community-brand-badge";
import type { HomeDataset } from "@/data/home/types";
import { useFeedUiStore } from "@/stores/feed-ui-store";

export function HomeEmptyState({ dataset }: { dataset: HomeDataset }) {
  const setCommunityPreviewId = useFeedUiStore(
    (s) => s.setCommunityPreviewId,
  );

  return (
    <div className="mx-auto flex w-full max-w-[880px] flex-col gap-6 py-4">
      <header>
        <p className="text-[0.7rem] tracking-[0.14em] text-glitch-muted">
          YOUR COMMUNITIES, IN MOTION
        </p>
        <h1 className="mt-1.5 font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-[1.85rem]">
          Find your first community.
        </h1>
        <p className="mt-1.5 max-w-xl text-sm text-glitch-muted">
          Home fills with announcements, discussions, and playtests once you
          join a space. Until then — explore what&apos;s open.
        </p>
      </header>

      <ul className="grid gap-3 sm:grid-cols-2">
        {dataset.discover.map((c) => (
          <li key={c.id}>
            <button
              type="button"
              onClick={() => setCommunityPreviewId(c.id)}
              className="group flex w-full flex-col overflow-hidden rounded-2xl border border-glitch-border/70 bg-glitch-surface/30 text-left outline-none transition-colors hover:border-glitch-border focus-visible:ring-2 focus-visible:ring-glitch-accent"
            >
              <span className="relative aspect-[16/9] w-full">
                {c.coverImage ? (
                  <Image
                    src={c.coverImage}
                    alt=""
                    fill
                    sizes="400px"
                    className="pointer-events-none object-cover transition-transform duration-400 group-hover:scale-[1.03]"
                  />
                ) : null}
                <span
                  className="absolute inset-0 bg-gradient-to-t from-glitch-bg/90 to-transparent"
                  aria-hidden
                />
                <span className="absolute bottom-3 left-3">
                  <CommunityBrandBadge community={c} size="md" />
                </span>
              </span>
              <span className="flex flex-col gap-1 p-4 pt-3">
                <span className="font-display text-base font-semibold text-glitch-text">
                  {c.name}
                </span>
                <span className="text-xs text-glitch-muted line-clamp-2">
                  {c.description}
                </span>
                <span className="mt-1 text-[0.7rem] text-glitch-muted/80">
                  {c.category}
                </span>
              </span>
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}
