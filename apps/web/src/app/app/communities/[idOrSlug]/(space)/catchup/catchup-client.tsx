"use client";

import Link from "next/link";
import { CalendarDays, Sparkles } from "lucide-react";
import { useMemo } from "react";

import { CatchupPanel } from "@/components/catchup/catchup-panel";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";
import { ListSkeleton } from "@/components/common/states";
import { buttonVariants } from "@/components/ui/button";
import { useWorkspaceHydrate } from "@/hooks/use-workspace-hydrate";
import { useT } from "@/i18n/provider";

/** "Catch me up" for one community (AI-5): what happened while you were away. */
export function CatchupPageClient({ idOrSlug }: { idOrSlug: string }) {
  const t = useT();
  const community = useCommunityFromSlug(idOrSlug);
  const hydrate = useWorkspaceHydrate(idOrSlug, true);
  const channelNames = useMemo(
    () => Object.fromEntries((hydrate.data?.channels ?? []).map((c) => [c.id, c.name])),
    [hydrate.data?.channels],
  );

  return (
    <div className="mx-auto max-w-3xl px-4 py-6 sm:px-6">
      <header className="mb-6 flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="text-xs text-glitch-muted">{community?.name ?? ""}</p>
          <h1 className="mt-1 flex items-center gap-2 font-display text-2xl font-semibold text-glitch-text">
            <Sparkles className="size-6 text-glitch-accent" aria-hidden />
            {t("catchup.title")}
          </h1>
          <p className="mt-1 text-sm text-glitch-muted">{t("catchup.subtitle")}</p>
        </div>
        <Link href="/app/catchup/daily" className={buttonVariants({ size: "sm", variant: "outline" })}>
          <CalendarDays className="size-4" aria-hidden />
          {t("catchup.dailyLink")}
        </Link>
      </header>
      {community ? (
        <CatchupPanel key={community.id} communityId={community.id} slug={community.slug} channelNames={channelNames} />
      ) : (
        <ListSkeleton rows={4} avatar={false} />
      )}
    </div>
  );
}
