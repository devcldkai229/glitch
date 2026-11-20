"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { ChevronDown, Hash, Megaphone, Radio, Archive } from "lucide-react";

import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import type { ChannelNode, CommunityWorld } from "@/data/community/types";
import { buildVisibleTree } from "@/lib/community/channel-tree";
import { unreadBadgeLabel } from "@/lib/community/messaging-normalize";
import { canViewChannel } from "@/lib/community/permissions";
import { useReadStates } from "@/hooks/messaging/use-read-states";
import { cn } from "@/lib/utils";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { useT } from "@/i18n/provider";

function TypeIcon({ channel }: { channel: ChannelNode }) {
  if (channel.state === "ARCHIVED") {
    return <Archive className="size-3.5 shrink-0 opacity-70" aria-hidden />;
  }
  if (channel.channelType === "ANNOUNCEMENT") {
    return <Megaphone className="size-3.5 shrink-0" aria-hidden />;
  }
  if (channel.channelType === "LIVE") {
    return <Radio className="size-3.5 shrink-0" aria-hidden />;
  }
  return <Hash className="size-3.5 shrink-0" aria-hidden />;
}

export function ChannelTree({ community }: { community: CommunityWorld }) {
  const t = useT();
  const pathname = usePathname();
  const can = useMessagingCan();
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const collapsed = useCommunityWorkspaceStore((s) => s.collapsed);
  const toggleCollapsed = useCommunityWorkspaceStore((s) => s.toggleCollapsed);
  const bundleFromStore = useCommunityWorkspaceStore(
    (s) => s.bundles[community.id],
  );
  const bundle = bundleFromStore ?? ensureBundle(community.id);
  // Live #33 tree is already ACL-filtered; only drop DELETED + require VIEW_CHANNEL.
  const tree = buildVisibleTree(bundle, (ch) => canViewChannel(can, ch));
  const readStates = useReadStates(tree.flatMap((g) => g.channels.map((c) => c.id)));
  const canManage = can("MANAGE_CHANNELS");

  return (
    <nav aria-label={t("workspace.channels")} className="flex flex-col gap-1">
      {tree.map((group) => {
        const catId = group.category?.id ?? "uncategorized";
        const isCollapsed =
          collapsed[catId] ?? group.category?.collapsedDefault ?? false;
        const label = group.category?.name ?? t("workspace.uncategorized");

        return (
          <Collapsible
            key={catId}
            open={!isCollapsed}
            onOpenChange={() => toggleCollapsed(catId)}
          >
            <CollapsibleTrigger className="flex w-full items-center gap-1 rounded-md px-2 py-1.5 text-[10px] font-semibold tracking-[0.08em] text-glitch-muted uppercase hover:text-glitch-text">
              <ChevronDown
                className={cn(
                  "size-3 transition-transform",
                  isCollapsed && "-rotate-90",
                )}
                aria-hidden
              />
              {label}
            </CollapsibleTrigger>
            <CollapsibleContent className="mt-0.5 flex flex-col gap-0.5">
              {group.channels.map((channel) => {
                const href = `/app/communities/${community.slug}/channels/${channel.id}`;
                const active = pathname === href;
                // The server's unread counter (#22).
                const unreadApprox = active ? 0 : (readStates[channel.id]?.unread ?? 0);
                const unreadLabel = unreadBadgeLabel(unreadApprox);
                const showUnread =
                  !active && (channel.unread || unreadApprox > 0);
                return (
                  <Tooltip key={channel.id}>
                    <TooltipTrigger
                      render={
                        <Link
                          href={href}
                          className={cn(
                            "group relative flex items-center gap-2 rounded-md px-2 py-1.5 text-[13px] outline-none transition-colors focus-visible:ring-2 focus-visible:ring-glitch-accent",
                            active
                              ? "bg-glitch-accent/10 font-medium text-glitch-text"
                              : showUnread
                                ? "font-medium text-glitch-text hover:bg-glitch-surface/60"
                                : "text-glitch-muted hover:bg-glitch-surface/60 hover:text-glitch-text",
                            channel.state === "ARCHIVED" && "opacity-60",
                          )}
                          aria-current={active ? "page" : undefined}
                        />
                      }
                    >
                      {active ? (
                        <span
                          aria-hidden
                          className="absolute top-1/2 left-0 h-4 w-0.5 -translate-y-1/2 rounded-full bg-glitch-accent"
                        />
                      ) : null}
                      <TypeIcon channel={channel} />
                      <span className="min-w-0 flex-1 truncate">
                        {channel.name}
                      </span>
                      {showUnread ? (
                        unreadLabel ? (
                          <span
                            aria-label={t("workspace.unreadCount", { count: unreadLabel })}
                            className="min-w-4 rounded-full bg-glitch-accent/90 px-1 text-center text-[10px] font-semibold text-glitch-bg"
                            title={t("workspace.unreadCount", { count: unreadLabel })}
                          >
                            {unreadLabel}
                          </span>
                        ) : (
                          <span
                            aria-label={t("workspace.unreadDot")}
                            className="size-2 shrink-0 rounded-full bg-glitch-accent"
                          />
                        )
                      ) : null}
                    </TooltipTrigger>
                    <TooltipContent side="right">
                      {channel.topic || `#${channel.slug}`}
                      {canManage ? ` · v${channel.version}` : ""}
                    </TooltipContent>
                  </Tooltip>
                );
              })}
            </CollapsibleContent>
          </Collapsible>
        );
      })}
    </nav>
  );
}
