"use client";

import Image from "next/image";
import { useRouter } from "next/navigation";
import { ChevronDown, Home, Info, Layers, Newspaper, Radio, Settings2, Sparkles, UserPlus, Users } from "lucide-react";

import { LifecycleBadges } from "@/components/community/admin/lifecycle-badges";
import { ChannelSwitcher } from "@/components/community/workspace/channel-switcher";
import { PendingJoinRequests } from "@/components/community/workspace/pending-join-requests";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { useT } from "@/i18n/provider";
import { communityAccentClass } from "@/lib/home/community-accent";
import { cn } from "@/lib/utils";

/**
 * Compact community header: topic artwork strip + name. Administrative
 * destinations live in its menu (same permission gates as before) instead of
 * a row of buttons competing with the channel list.
 */
export function CommunityNavHeader({ community }: { community: CommunityWorld }) {
  const { can } = useLiveCommunityGate();
  const t = useT();
  const router = useRouter();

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
  const base = `/app/communities/${community.slug}`;
  const art = community.coverImage || community.artwork;

  return (
    <div className="border-b border-glitch-border/70">
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <button
              type="button"
              className="group relative flex h-[76px] w-full items-end overflow-hidden px-3 pb-2.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:ring-inset"
              aria-label={t("workspace.communityMenu", { name: community.name })}
            />
          }
        >
          {art ? (
            <Image
              src={art}
              alt=""
              fill
              sizes="280px"
              priority
              className="object-cover opacity-90 transition duration-500 motion-safe:group-hover:scale-[1.04] group-hover:opacity-100"
            />
          ) : (
            <span className={cn("absolute inset-0", communityAccentClass(community.accent))} aria-hidden />
          )}
          <span className="absolute inset-0 bg-linear-to-t from-glitch-bg/95 via-glitch-bg/45 to-transparent" aria-hidden />
          <span className="relative flex min-w-0 flex-1 items-center gap-2">
            <span className="min-w-0 flex-1">
              <span className="block truncate font-display text-[15px] leading-tight font-semibold text-glitch-text drop-shadow">
                {community.name}
              </span>
              <span className="mt-1 flex flex-wrap gap-1">
                <LifecycleBadges communityId={community.id} />
              </span>
            </span>
            <ChevronDown
              className="size-4 shrink-0 text-glitch-text/70 transition-transform group-data-[popup-open]:rotate-180"
              aria-hidden
            />
          </span>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="min-w-60">
          <DropdownMenuGroup>
            <DropdownMenuItem onClick={() => router.push(`${base}/overview`)}>
              <Home />
              {t("workspace.navHome")}
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => router.push(`${base}/catchup`)}>
              <Sparkles />
              {t("catchup.navItem")}
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => router.push(`${base}/glints`)}>
              <Newspaper />
              {t("glints.tabs.news")}
            </DropdownMenuItem>
            {can("START_LIVE") ? (
              <DropdownMenuItem onClick={() => router.push(`/app/live/studio?community=${community.id}`)}>
                <Radio />
                {t("live.goLive")}
              </DropdownMenuItem>
            ) : null}
            <DropdownMenuItem onClick={() => router.push(`${base}/members`)}>
              <Users />
              {t("workspace.navMembers")}
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => router.push(base)}>
              <Info />
              {t("workspace.navInfo")}
            </DropdownMenuItem>
          </DropdownMenuGroup>
          {showChannels || showSettings || showInvites ? <DropdownMenuSeparator /> : null}
          <DropdownMenuGroup>
            {showInvites ? (
              <DropdownMenuItem onClick={() => router.push(`${base}/settings/invites`)}>
                <UserPlus />
                {t("workspace.navInvites")}
              </DropdownMenuItem>
            ) : null}
            {showChannels ? (
              <DropdownMenuItem onClick={() => router.push(`${base}/manage`)}>
                <Layers />
                {t("workspace.navChannels")}
              </DropdownMenuItem>
            ) : null}
            {showSettings ? (
              <DropdownMenuItem onClick={() => router.push(`${base}/settings`)}>
                <Settings2 />
                {t("workspace.navSettings")}
              </DropdownMenuItem>
            ) : null}
          </DropdownMenuGroup>
        </DropdownMenuContent>
      </DropdownMenu>
      <div className="px-2 pt-2 pb-1.5">
        <ChannelSwitcher community={community} />
      </div>
      <PendingJoinRequests community={community} />
    </div>
  );
}
