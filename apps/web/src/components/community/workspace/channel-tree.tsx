"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Fragment } from "react";
import { ChevronDown, Hash, Megaphone, Radio, Archive, Volume2 } from "lucide-react";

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
import { useJoinVoice } from "@/components/voice/use-join-voice";
import { leftOnPurpose } from "@/lib/voice/left-marker";
import { VoiceRoomMembers } from "@/components/voice/voice-room-members";
import { VoiceTimer } from "@/components/voice/voice-timer";
import { useRoomSpeaking } from "@/components/voice/speaking-ripple";
import { useVoiceRosters } from "@/hooks/use-voice-rosters";
import { useVoiceStore } from "@/stores/voice-store";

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
  if (channel.channelType === "VOICE") {
    return <VoiceChannelIcon channelId={channel.id} />;
  }
  return <Hash className="size-3.5 shrink-0" aria-hidden />;
}

/** Speaker icon: green and gently pulsing while someone in the room talks. */
function VoiceChannelIcon({ channelId }: { channelId: string }) {
  const talking = useRoomSpeaking(channelId);
  return (
    <Volume2
      className={cn("size-4 shrink-0 transition-colors", talking && "voice-icon-pulse text-glitch-success")}
      aria-hidden
    />
  );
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
  const canConnect = can("CONNECT_VOICE");
  const voiceIds = tree.flatMap((g) => g.channels.filter((c) => c.channelType === "VOICE").map((c) => c.id));
  useVoiceRosters(voiceIds);
  const join = useJoinVoice();
  const voiceChannelId = useVoiceStore((s) => (s.status === "idle" ? null : s.target?.channelId ?? null));
  const voiceCounts = useVoiceStore((s) => s.rosters);

  return (
    <nav aria-label={t("workspace.channels")} className="flex flex-col gap-3">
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
            <CollapsibleTrigger className="group/cat flex w-full items-center gap-1 rounded-md px-1 pb-1 text-[11px] font-semibold tracking-[0.06em] text-glitch-muted/90 uppercase outline-none hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent">
              <ChevronDown
                className={cn(
                  "size-3 shrink-0 opacity-70 transition-transform group-hover/cat:opacity-100",
                  isCollapsed && "-rotate-90",
                )}
                aria-hidden
              />
              <span className="truncate">{label}</span>
            </CollapsibleTrigger>
            <CollapsibleContent className="flex flex-col gap-px">
              {group.channels.map((channel) => {
                const href = `/app/communities/${community.slug}/channels/${channel.id}`;
                const active = pathname === href;
                // The server's unread counter (#22).
                const unreadApprox = active ? 0 : (readStates[channel.id]?.unread ?? 0);
                const unreadLabel = unreadBadgeLabel(unreadApprox);
                const isVoice = channel.channelType === "VOICE";
                const showUnread = !active && (channel.unread || unreadApprox > 0);
                const inRoom = isVoice && voiceChannelId === channel.id;
                const voiceCount = isVoice ? Object.keys(voiceCounts[channel.id] ?? {}).length : 0;
                const onVoiceClick = () => {
                  if (!isVoice || inRoom || !canConnect || channel.state === "ARCHIVED") return;
                  // After hanging up, the link only opens the room; Join is on its page.
                  if (leftOnPurpose(channel.id)) return;
                  void join({
                    channelId: channel.id,
                    channelName: channel.name,
                    communityId: community.id,
                    communitySlug: community.slug,
                    communityName: community.name,
                  });
                };
                return (
                  <Fragment key={channel.id}>
                  <Tooltip>
                    <TooltipTrigger
                      render={
                        <Link
                          href={href}
                          className={cn(
                            "group relative flex h-8 items-center gap-2 rounded-md px-2 text-[14px] outline-none transition-colors focus-visible:ring-2 focus-visible:ring-glitch-accent",
                            active
                              ? "bg-glitch-surface-2 font-medium text-glitch-text"
                              : showUnread
                                ? "font-semibold text-glitch-text hover:bg-glitch-surface/70"
                                : "text-glitch-muted hover:bg-glitch-surface/70 hover:text-glitch-text/90",
                            channel.state === "ARCHIVED" && "opacity-60",
                          )}
                          aria-current={active ? "page" : undefined}
                          onClick={isVoice ? onVoiceClick : undefined}
                        />
                      }
                    >
                      {active || showUnread ? (
                        <span
                          aria-hidden
                          className={cn(
                            "absolute top-1/2 -left-2 w-1 -translate-y-1/2 rounded-r-full",
                            active ? "h-5 bg-glitch-accent" : "h-2 bg-glitch-text",
                          )}
                        />
                      ) : null}
                      <TypeIcon channel={channel} />
                      <span className={cn("min-w-0 flex-1 truncate", inRoom && "text-glitch-success")}>
                        {channel.name}
                      </span>
                      {isVoice ? <VoiceTimer channelId={channel.id} /> : null}
                      {isVoice && channel.userLimit && voiceCount > 0 ? (
                        <span className="shrink-0 rounded-md bg-glitch-surface-2 px-1.5 py-px text-[11px] tabular-nums text-glitch-muted">
                          {String(voiceCount).padStart(2, "0")}/{String(channel.userLimit).padStart(2, "0")}
                        </span>
                      ) : null}
                      {showUnread ? (
                        unreadLabel ? (
                          <span
                            aria-label={t("workspace.unreadCount", { count: unreadLabel })}
                            className="shrink-0 rounded-md bg-glitch-surface-2 px-1.5 py-px text-[11px] font-medium tabular-nums text-glitch-text/80"
                            title={t("workspace.unreadCount", { count: unreadLabel })}
                          >
                            {unreadLabel}
                          </span>
                        ) : (
                          <span aria-label={t("workspace.unreadDot")} className="sr-only" />
                        )
                      ) : null}
                    </TooltipTrigger>
                    <TooltipContent side="right">
                      {channel.topic || `#${channel.slug}`}
                      {canManage ? ` · v${channel.version}` : ""}
                    </TooltipContent>
                  </Tooltip>
                  {isVoice ? <VoiceRoomMembers channelId={channel.id} /> : null}
                  </Fragment>
                );
              })}
            </CollapsibleContent>
          </Collapsible>
        );
      })}
    </nav>
  );
}
