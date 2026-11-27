"use client";

import Image from "next/image";
import Link from "next/link";
import { Settings2, Users } from "lucide-react";

import { LifecycleBadges } from "@/components/community/admin/lifecycle-badges";
import { ChannelSwitcher } from "@/components/community/workspace/channel-switcher";
import { buttonVariants } from "@/components/ui/button";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { useT } from "@/i18n/provider";
import { communityAccentClass } from "@/lib/home/community-accent";
import { cn } from "@/lib/utils";

export function CommunityNavHeader({ community }: { community: CommunityWorld }) {
  const { can } = useLiveCommunityGate();
  const t = useT();

  const showChannels = can("MANAGE_CHANNELS");
  const showSettings =
    can("MANAGE_COMMUNITY") ||
    can("MANAGE_ROLES") ||
    can("MANAGE_MEMBERS") ||
    can("MODERATE_MEMBERS") ||
    can("BAN_MEMBERS") ||
    can("CREATE_INVITE") ||
    can("MANAGE_INVITES") ||
    can("VIEW_AUDIT_LOG");
  const showInvites = can("CREATE_INVITE") || can("MANAGE_INVITES");

  return (
    <div className="border-b border-glitch-border/80 p-3">
      <div className="group relative mb-3 aspect-[1.85/1] overflow-hidden rounded-2xl ring-1 ring-glitch-border/50 transition motion-safe:hover:ring-glitch-accent/30">
        {community.coverImage ? (
          <Image
            src={community.coverImage}
            alt=""
            fill
            className="object-cover transition duration-500 motion-safe:group-hover:scale-[1.03]"
            sizes="300px"
            priority
          />
        ) : (
          // No cover uploaded: the community accent gradient, never <Image src="">.
          <div className={cn("absolute inset-0", communityAccentClass(community.accent))} aria-hidden />
        )}
        <div className="absolute inset-0 bg-gradient-to-t from-glitch-bg via-glitch-bg/50 to-transparent" />
        <div className="absolute bottom-2.5 left-2.5 right-2.5">
          <div className="mb-1.5 flex flex-wrap gap-1">
            <LifecycleBadges communityId={community.id} />
          </div>
          <div className="flex items-end gap-2.5">
            <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-glitch-surface/90 font-display text-sm font-semibold text-glitch-text shadow-lg ring-1 ring-white/10 backdrop-blur">
              {community.lettermark}
            </span>
            <div className="min-w-0">
              <p className="font-display text-base font-semibold leading-tight text-glitch-text drop-shadow">
                {community.name}
              </p>
              <p className="mt-0.5 line-clamp-2 text-[11px] leading-snug text-glitch-muted">
                {community.description}
              </p>
            </div>
          </div>
        </div>
      </div>

      <div className="mb-2 flex items-center gap-1">
        <ChannelSwitcher community={community} />
      </div>

      <div className="flex flex-wrap gap-1">
        <Link
          href={`/app/communities/${community.slug}/overview`}
          className={cn(
            buttonVariants({ variant: "ghost", size: "sm" }),
            "h-7 px-2 text-xs text-glitch-muted",
          )}
        >
          {t("workspace.navHome")}
        </Link>
        <Link
          href={`/app/communities/${community.slug}/members`}
          className={cn(
            buttonVariants({ variant: "ghost", size: "sm" }),
            "h-7 gap-1 px-2 text-xs text-glitch-muted",
          )}
        >
          <Users className="size-3" aria-hidden />
          {t("workspace.navMembers")}
        </Link>
        {showChannels ? (
          <Link
            href={`/app/communities/${community.slug}/manage`}
            className={cn(
              buttonVariants({ variant: "ghost", size: "sm" }),
              "h-7 gap-1 px-2 text-xs text-glitch-muted",
            )}
          >
            <Settings2 className="size-3" aria-hidden />
            {t("workspace.navChannels")}
          </Link>
        ) : null}
        {showSettings ? (
          <Link
            href={`/app/communities/${community.slug}/settings`}
            className={cn(
              buttonVariants({ variant: "ghost", size: "sm" }),
              "h-7 px-2 text-xs text-glitch-muted",
            )}
          >
            {t("workspace.navSettings")}
          </Link>
        ) : null}
        {showInvites ? (
          <Link
            href={`/app/communities/${community.slug}/settings/invites`}
            className={cn(
              buttonVariants({ variant: "ghost", size: "sm" }),
              "h-7 px-2 text-xs text-glitch-muted",
            )}
          >
            {t("workspace.navInvites")}
          </Link>
        ) : null}
      </div>
    </div>
  );
}
