"use client";

import Link from "next/link";
import {
  Archive,
  Hash,
  Megaphone,
  MessageSquare,
  Pin,
  Radio,
  Search,
  Shield,
  Users,
} from "lucide-react";

import { StatusBadge } from "@/components/community/status-badge";
import { Button, buttonVariants } from "@/components/ui/button";
import type { ChannelNode, CommunityWorld } from "@/data/community/types";
import {
  canManageRoles,
  channelTypeLabel,
} from "@/lib/community/permissions";
import { cn } from "@/lib/utils";
import {
  type ContextPanelMode,
  useCommunityWorkspaceStore,
} from "@/stores/community-workspace-store";

function HeaderIcon({ channel }: { channel: ChannelNode }) {
  if (channel.channelType === "ANNOUNCEMENT") {
    return <Megaphone className="size-5 text-glitch-accent" aria-hidden />;
  }
  if (channel.channelType === "LIVE") {
    return <Radio className="size-5 text-glitch-accent" aria-hidden />;
  }
  return <Hash className="size-5 text-glitch-accent" aria-hidden />;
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
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const contextPanel = useCommunityWorkspaceStore((s) => s.contextPanel);
  const setContextPanel = useCommunityWorkspaceStore((s) => s.setContextPanel);

  function toggle(mode: ContextPanelMode) {
    setContextPanel(contextPanel === mode ? null : mode);
  }

  return (
    <header className="flex shrink-0 flex-wrap items-start gap-3 border-b border-glitch-border/70 bg-glitch-bg/80 px-4 py-3 backdrop-blur-sm sm:px-5">
      <HeaderIcon channel={channel} />
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <h1 className="font-display text-lg font-semibold text-glitch-text">
            {channel.name}
          </h1>
          <StatusBadge
            tone={
              channel.channelType === "ANNOUNCEMENT" ? "accent" : "neutral"
            }
          >
            {channelTypeLabel(channel.channelType)}
          </StatusBadge>
          {channel.state === "ARCHIVED" ? (
            <StatusBadge tone="warn">
              <Archive className="mr-1 inline size-3" aria-hidden />
              Archived
            </StatusBadge>
          ) : null}
          {channel.visibility === "PRIVATE" ? (
            <StatusBadge tone="danger">Private</StatusBadge>
          ) : null}
        </div>
        {channel.topic ? (
          <p className="mt-0.5 truncate text-sm text-glitch-muted">
            {channel.topic}
          </p>
        ) : null}
      </div>
      <div className="flex flex-wrap items-center gap-1">
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className={cn(
            "h-8 gap-1 text-xs text-glitch-muted",
            contextPanel === "pins" && "bg-glitch-surface text-glitch-text",
          )}
          onClick={() => toggle("pins")}
          title="Pinned messages"
        >
          <Pin className="size-3.5" aria-hidden />
          {pinnedCount > 0 ? pinnedCount : null}
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-8 gap-1 text-xs text-glitch-muted"
          aria-label="Threads"
          title="Open a message’s thread from the timeline"
          onClick={() => toggle("channel")}
        >
          <MessageSquare className="size-3.5" aria-hidden />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-8 w-8 p-0 text-glitch-muted"
          aria-label="Jump / search (preview)"
          disabled
          title="Server search not implemented — use in-channel scroll"
        >
          <Search className="size-3.5" />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className={cn(
            "h-8 w-8 p-0 text-glitch-muted",
            contextPanel === "members" && "bg-glitch-surface text-glitch-text",
          )}
          aria-label="Members"
          onClick={() => toggle("members")}
        >
          <Users className="size-3.5" />
        </Button>
        {canManageRoles(persona) || persona === "owner" ? (
          <Link
            href={`/app/communities/${community.slug}/channels/${channel.id}/permissions`}
            className={cn(
              buttonVariants({ variant: "outline", size: "sm" }),
              "h-8 gap-1 border-glitch-border text-xs",
            )}
          >
            <Shield className="size-3.5" aria-hidden />
            Permissions
          </Link>
        ) : null}
      </div>
    </header>
  );
}
