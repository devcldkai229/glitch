"use client";

import { type ReactNode, useEffect, useState } from "react";
import Link from "next/link";
import {
  Archive,
  Hash,
  Info,
  Megaphone,
  ScanSearch,
  Pin,
  Radio,
  Volume2,
  Search,
  Shield,
  Users,
} from "lucide-react";

import { StatusBadge } from "@/components/community/status-badge";
import { SearchSheet } from "@/components/search/search-sheet";
import { ConnectionStatusIndicator } from "@/components/realtime/connection-status-indicator";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import type { ChannelNode, CommunityWorld } from "@/data/community/types";
import { cn } from "@/lib/utils";
import {
  type ContextPanelMode,
  useCommunityWorkspaceStore,
} from "@/stores/community-workspace-store";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { useT } from "@/i18n/provider";

function HeaderIcon({ channel }: { channel: ChannelNode }) {
  if (channel.channelType === "ANNOUNCEMENT") {
    return <Megaphone className="size-4 text-glitch-accent" aria-hidden />;
  }
  if (channel.channelType === "LIVE") {
    return <Radio className="size-4 text-glitch-accent" aria-hidden />;
  }
  if (channel.channelType === "VOICE") {
    return <Volume2 className="size-4 text-glitch-accent" aria-hidden />;
  }
  return <Hash className="size-4 text-glitch-accent" aria-hidden />;
}

export function ChannelHeader({
  community,
  channel,
  pinnedCount,
}: {
  community: CommunityWorld;
  channel: ChannelNode;
  pinnedCount: number;
}) {
  const t = useT();
  const can = useMessagingCan();
  const contextPanel = useCommunityWorkspaceStore((s) => s.contextPanel);
  const setContextPanel = useCommunityWorkspaceStore((s) => s.setContextPanel);
  const connectionState = useCommunityWorkspaceStore((s) => s.connectionState);

  const [searchOpen, setSearchOpen] = useState(false);
  // Ctrl/Cmd+Shift+F opens search from anywhere in the channel.
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key.toLowerCase() === "f") {
        e.preventDefault();
        setSearchOpen(true);
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  function toggle(mode: ContextPanelMode) {
    setContextPanel(contextPanel === mode ? null : mode);
  }

  return (
    <TooltipProvider delay={280}>
      <header className="sticky top-0 z-20 flex shrink-0 items-center gap-2 border-b border-glitch-border/70 bg-glitch-bg/92 px-3 py-2 backdrop-blur-md sm:px-4">
        <HeaderIcon channel={channel} />
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-1.5">
            <h1 className="truncate font-display text-sm font-semibold text-glitch-text sm:text-base">
              {channel.name}
            </h1>
            <StatusBadge
              tone={
                channel.channelType === "ANNOUNCEMENT" ? "accent" : "neutral"
              }
            >
              {t(`manage.types.${channel.channelType}`)}
            </StatusBadge>
            {channel.state === "ARCHIVED" ? (
              <StatusBadge tone="warn">
                <Archive className="mr-1 inline size-3" aria-hidden />
                Archived
              </StatusBadge>
            ) : null}
            {channel.visibility === "PRIVATE" ? (
              <StatusBadge tone="danger">{t("workspace.private")}</StatusBadge>
            ) : null}
            <ConnectionStatusIndicator state={connectionState} />
          </div>
          {channel.topic ? (
            <p className="mt-0.5 truncate text-[11px] text-glitch-muted sm:text-xs">
              {channel.topic}
            </p>
          ) : null}
        </div>
        <div className="flex shrink-0 items-center gap-0.5">
          <HeaderTool
            label={t("workspace.pinnedMessages")}
            active={contextPanel === "pins"}
            onClick={() => toggle("pins")}
          >
            <Pin className="size-3.5" aria-hidden />
            {pinnedCount > 0 ? (
              <span className="text-[10px] tabular-nums">{pinnedCount}</span>
            ) : null}
          </HeaderTool>
          <HeaderTool
            label={t("workspace.channelInfo")}
            active={contextPanel === "channel"}
            onClick={() => toggle("channel")}
          >
            <Info className="size-3.5" />
          </HeaderTool>
          <HeaderTool
            label={t("lens.open")}
            active={contextPanel === "lens"}
            onClick={() => toggle("lens")}
          >
            <ScanSearch className="size-3.5" />
          </HeaderTool>
          <HeaderTool label={t("workspace.searchOpen")} active={searchOpen} onClick={() => setSearchOpen(true)}>
            <Search className="size-3.5" />
          </HeaderTool>
          <HeaderTool
            label={t("workspace.members")}
            active={contextPanel === "members"}
            onClick={() => toggle("members")}
          >
            <Users className="size-3.5" />
          </HeaderTool>
          {can("MANAGE_ROLES") || can("ADMINISTRATOR") ? (
            <Tooltip>
              <TooltipTrigger
                render={
                  <Link
                    href={`/app/communities/${community.slug}/channels/${channel.id}/permissions`}
                    className={cn(
                      buttonVariants({ variant: "outline", size: "sm" }),
                      "ml-1 h-7 gap-1 border-glitch-border px-2 text-[11px]",
                    )}
                  />
                }
              >
                <Shield className="size-3.5" aria-hidden />
                <span className="hidden sm:inline">{t("workspace.permissions")}</span>
              </TooltipTrigger>
              <TooltipContent>{t("workspace.channelPermissions")}</TooltipContent>
            </Tooltip>
          ) : null}
        </div>
      </header>
      <SearchSheet open={searchOpen} onOpenChange={setSearchOpen} community={community} channel={channel} />
    </TooltipProvider>
  );
}

function HeaderTool({
  label,
  children,
  onClick,
  active,
  disabled,
}: {
  label: string;
  children: ReactNode;
  onClick?: () => void;
  active?: boolean;
  disabled?: boolean;
}) {
  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={disabled}
            aria-label={label}
            onClick={onClick}
            className={cn(
              "h-7 gap-1 px-1.5 text-glitch-muted motion-safe:transition-colors motion-safe:duration-200",
              active && "bg-glitch-surface text-glitch-text",
            )}
          />
        }
      >
        {children}
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  );
}
