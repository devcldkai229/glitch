"use client";

import Link from "next/link";

import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { buttonVariants } from "@/components/ui/button";
import { COMMUNITY_WORLDS } from "@/data/community/fixtures";
import { communityById } from "@/data/home/home-fixtures";
import type { HomeDataset } from "@/data/home/types";
import { cn } from "@/lib/utils";
import { useFeedUiStore } from "@/stores/feed-ui-store";
import { useShell } from "@/components/app-shell/shell-context";

/** Soft bridge: Home cover → CE01 world when the same topic art is used. */
function ce01SlugForCover(coverImage?: string): string | undefined {
  if (!coverImage) return undefined;
  return COMMUNITY_WORLDS.find((w) => w.coverImage === coverImage)?.slug;
}

export function CommunityPreviewSheet({
  dataset,
}: {
  dataset: HomeDataset;
}) {
  const id = useFeedUiStore((s) => s.communityPreviewId);
  const setId = useFeedUiStore((s) => s.setCommunityPreviewId);
  const { showNotice } = useShell();
  const community = id ? communityById(dataset, id) : undefined;
  const ce01Slug = ce01SlugForCover(community?.coverImage);

  return (
    <Sheet
      open={Boolean(id)}
      onOpenChange={(open) => {
        if (!open) setId(null);
      }}
    >
      <SheetContent side="right" className="w-full sm:max-w-md">
        <SheetHeader>
          <SheetTitle>{community?.name ?? "Community"}</SheetTitle>
          <SheetDescription>
            {community?.category ?? "Local preview"}
          </SheetDescription>
        </SheetHeader>
        <div className="flex flex-1 flex-col gap-4 overflow-y-auto px-4 pb-4">
          {community?.coverImage ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={community.coverImage}
              alt=""
              className="aspect-[2/1] w-full rounded-xl object-cover"
            />
          ) : null}
          <p className="text-[15px] leading-relaxed text-glitch-muted">
            {community?.description}
          </p>
          <dl className="grid grid-cols-2 gap-2 text-xs">
            <div className="rounded-lg border border-glitch-border px-2.5 py-2">
              <dt className="text-glitch-muted">Members</dt>
              <dd className="mt-0.5 font-medium text-glitch-text">
                {community?.memberCount.toLocaleString() ?? "—"}
              </dd>
            </div>
            <div className="rounded-lg border border-glitch-border px-2.5 py-2">
              <dt className="text-glitch-muted">Status</dt>
              <dd className="mt-0.5 font-medium text-glitch-text">
                {community?.isJoined ? "Joined" : "Not joined"}
              </dd>
            </div>
          </dl>
          {!community?.isJoined ? (
            <p className="text-xs text-glitch-muted">
              Joining is not persisted in this preview. No membership is
              created.
            </p>
          ) : null}
          {ce01Slug ? (
            <Link
              href={`/app/communities/${ce01Slug}`}
              className={cn(buttonVariants(), "mt-auto")}
              onClick={() => setId(null)}
            >
              {community?.isJoined ? "Open community" : "Explore community →"}
            </Link>
          ) : (
            <button
              type="button"
              className={cn(
                buttonVariants({
                  variant: community?.isJoined ? "outline" : "default",
                }),
                "mt-auto",
              )}
              onClick={() =>
                showNotice(
                  community?.isJoined
                    ? "Open community coming soon"
                    : "Join not available yet",
                  community?.isJoined
                    ? "Community workspace routes ship later."
                    : "This preview does not create real memberships.",
                )
              }
            >
              {community?.isJoined
                ? "Open community (soon)"
                : "Explore community →"}
            </button>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
