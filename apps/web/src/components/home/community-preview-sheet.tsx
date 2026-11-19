"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { useSession } from "next-auth/react";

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
import { getCommunityPreview } from "@/lib/api/community";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { cn } from "@/lib/utils";
import { useFeedUiStore } from "@/stores/feed-ui-store";
import { useShell } from "@/components/app-shell/shell-context";
import { sessionCredential } from "@/lib/bff/session-shape";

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
  const live = isCommunityLive();
  const id = useFeedUiStore((s) => s.communityPreviewId);
  const setId = useFeedUiStore((s) => s.setCommunityPreviewId);
  const { showNotice } = useShell();
  const { data: session } = useSession();
  const accessToken = sessionCredential(session);
  const community = id ? communityById(dataset, id) : undefined;
  const idOrSlug = community?.slug ?? community?.id ?? id ?? "";

  const previewQ = useQuery({
    queryKey: ["community", "preview", idOrSlug],
    queryFn: async () => getCommunityPreview(accessToken ?? "", idOrSlug),
    enabled: live && Boolean(id) && Boolean(idOrSlug),
    staleTime: 30_000,
  });

  const name = previewQ.data?.name ?? community?.name ?? "Community";
  const description =
    previewQ.data?.description ?? community?.description ?? "";
  const memberCount =
    previewQ.data?.member_count ?? community?.memberCount ?? 0;
  const category = community?.category ?? previewQ.data?.visibility ?? "Community";
  const coverImage = community?.coverImage;
  const isJoined = community?.isJoined ?? false;
  const ce01Slug =
    previewQ.data?.slug ??
    community?.slug ??
    ce01SlugForCover(community?.coverImage);
  const openHref = ce01Slug ? `/app/communities/${ce01Slug}` : null;

  return (
    <Sheet
      open={Boolean(id)}
      onOpenChange={(open) => {
        if (!open) setId(null);
      }}
    >
      <SheetContent side="right" className="w-full sm:max-w-md">
        <SheetHeader>
          <SheetTitle>{name}</SheetTitle>
          <SheetDescription>
            {live
              ? previewQ.isLoading
                ? "Loading preview…"
                : category
              : (community?.category ?? "Local preview")}
          </SheetDescription>
        </SheetHeader>
        <div className="flex flex-1 flex-col gap-4 overflow-y-auto px-4 pb-4">
          {coverImage ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={coverImage}
              alt=""
              className="aspect-[2/1] w-full rounded-xl object-cover"
            />
          ) : null}
          <p className="text-[15px] leading-relaxed text-glitch-muted">
            {description || "No description."}
          </p>
          {live && previewQ.isError ? (
            <p className="text-xs text-glitch-muted">
              {previewQ.error instanceof Error
                ? previewQ.error.message
                : "Could not load Community preview."}
            </p>
          ) : null}
          <dl className="grid grid-cols-2 gap-2 text-xs">
            <div className="rounded-lg border border-glitch-border px-2.5 py-2">
              <dt className="text-glitch-muted">Members</dt>
              <dd className="mt-0.5 font-medium text-glitch-text">
                {memberCount.toLocaleString()}
              </dd>
            </div>
            <div className="rounded-lg border border-glitch-border px-2.5 py-2">
              <dt className="text-glitch-muted">Status</dt>
              <dd className="mt-0.5 font-medium text-glitch-text">
                {isJoined ? "Joined" : "Not joined"}
              </dd>
            </div>
          </dl>
          {!live && !isJoined ? (
            <p className="text-xs text-glitch-muted">
              Joining is not persisted in this preview. No membership is
              created.
            </p>
          ) : null}
          {openHref ? (
            <Link
              href={openHref}
              className={cn(buttonVariants(), "mt-auto")}
              onClick={() => setId(null)}
            >
              {isJoined ? "Open community" : "Explore community →"}
            </Link>
          ) : (
            <button
              type="button"
              className={cn(
                buttonVariants({
                  variant: isJoined ? "outline" : "default",
                }),
                "mt-auto",
              )}
              onClick={() =>
                showNotice(
                  isJoined
                    ? "Open community coming soon"
                    : "Join not available yet",
                  isJoined
                    ? "Community workspace routes ship later."
                    : "This preview does not create real memberships.",
                )
              }
            >
              {isJoined ? "Open community (soon)" : "Explore community →"}
            </button>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
