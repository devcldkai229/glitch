"use client";

import { ArrowDown, Bookmark, MessageSquare } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { MessageGroup } from "@/components/community/workspace/message-group";
import { Button } from "@/components/ui/button";
import type {
  CommunityWorkspaceBundle,
  SampleMessage,
} from "@/data/community/types";
import { connectionBlocksHistory } from "@/lib/community/messaging-connection";
import {
  buildMessageListItems,
  findUnreadBoundaryMessageId,
} from "@/lib/community/message-layout";
import { cn } from "@/lib/utils";
import { isMessagingLive } from "@/lib/messaging/messaging-data-source";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function ChannelMessageList({
  communityId,
  channelId,
  bundle,
  messages,
  announcement,
}: {
  communityId: string;
  channelId: string;
  bundle: CommunityWorkspaceBundle;
  messages: SampleMessage[];
  announcement?: boolean;
}) {
  const bottomRef = useRef<HTMLDivElement>(null);
  const scrollerRef = useRef<HTMLDivElement>(null);
  const prependOlder = useCommunityWorkspaceStore((s) => s.prependOlderPage);
  const jumpToMessage = useCommunityWorkspaceStore((s) => s.jumpToMessage);
  const connectionState = useCommunityWorkspaceStore((s) => s.connectionState);
  const messagingLive = isMessagingLive();
  // Live mode has no simulated connection: history is never blocked here.
  const historyBlocked = !messagingLive && connectionBlocksHistory(connectionState);
  const hasMoreBefore = useCommunityWorkspaceStore(
    (s) => s.bundles[communityId]?.hasMoreBefore?.[channelId],
  );
  const [showJump, setShowJump] = useState(false);
  const items = buildMessageListItems(messages);
  const unreadId = findUnreadBoundaryMessageId(messages);
  const hasUnread = items.some((i) => i.kind === "unread");

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ block: "end" });
  }, [channelId, bundle.communityId]);

  // New messages (own send or a poll) follow the bottom unless the reader scrolled up.
  const lastId = messages.at(-1)?.id;
  useEffect(() => {
    if (!showJump) bottomRef.current?.scrollIntoView({ block: "end" });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only when the newest message changes
  }, [lastId]);

  useEffect(() => {
    const el = scrollerRef.current;
    if (!el) return;
    function onScroll() {
      if (!el) return;
      const dist = el.scrollHeight - el.scrollTop - el.clientHeight;
      setShowJump(dist > 180);
    }
    el.addEventListener("scroll", onScroll, { passive: true });
    return () => el.removeEventListener("scroll", onScroll);
  }, [channelId]);

  if (messages.length === 0) {
    return (
      <div className="flex flex-1 flex-col items-center justify-center px-4 py-16 text-center">
        <MessageSquare className="mb-3 size-8 text-glitch-muted" aria-hidden />
        <p className="font-display text-base font-medium text-glitch-text">
          No messages yet
        </p>
        <p className="mt-1 max-w-sm text-sm text-glitch-muted">
          {messagingLive
            ? "This channel is quiet. Say hello to start the conversation."
            : "This channel is quiet. Composer drafts stay local until Messaging is wired."}
        </p>
      </div>
    );
  }

  return (
    <div className="relative flex min-h-0 flex-1 flex-col">
      <div
        ref={scrollerRef}
        className={cn(
          "flex-1 space-y-0.5 overflow-y-auto px-2 py-3 [scrollbar-width:none] sm:px-3 [&::-webkit-scrollbar]:hidden",
          announcement && "space-y-4 px-3 sm:px-5",
        )}
      >
        {messagingLive && hasMoreBefore === false ? (
          <p className="px-3 pb-2 text-center text-[11px] text-glitch-muted">
            Beginning of the channel
          </p>
        ) : (
        <div className="flex justify-center px-3 pb-2">
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 text-[11px] text-glitch-muted"
            disabled={historyBlocked}
            title={
              historyBlocked
                ? `Simulated ${connectionState} — gap/backfill blocked`
                : messagingLive
                  ? "Load the previous 50 messages"
                  : "Prepend older fixture page (in-memory)"
            }
            onClick={() => prependOlder(communityId, channelId)}
          >
            {historyBlocked
              ? "Gap — reconnect to backfill (sim)"
              : messagingLive
                ? "Load older messages"
                : "Load older (local)"}
          </Button>
        </div>
        )}
        {items.map((item) => {
          if (item.kind === "date") {
            return (
              <div
                key={item.id}
                className="flex items-center gap-3 px-3 py-3"
                role="separator"
              >
                <span className="h-px flex-1 bg-glitch-border/60" />
                <span className="text-[11px] font-medium uppercase tracking-wide text-glitch-muted">
                  {item.label}
                </span>
                <span className="h-px flex-1 bg-glitch-border/60" />
              </div>
            );
          }
          if (item.kind === "unread") {
            return (
              <div
                key={item.id}
                id="unread-marker"
                className="sticky top-0 z-[5] flex items-center gap-3 bg-glitch-bg/90 px-3 py-2 backdrop-blur-sm"
                role="separator"
              >
                <span className="h-px flex-1 bg-glitch-accent/55" />
                <span className="text-[11px] font-semibold uppercase tracking-wide text-glitch-accent">
                  New messages
                </span>
                <span className="h-px flex-1 bg-glitch-accent/55" />
              </div>
            );
          }
          return (
            <MessageGroup
              key={item.message.id}
              bundle={bundle}
              message={item.message}
              showHeader={item.showHeader}
              announcement={announcement}
            />
          );
        })}
        <div ref={bottomRef} />
      </div>
      {showJump || hasUnread ? (
        <div className="pointer-events-none absolute bottom-3 left-1/2 z-10 flex -translate-x-1/2 gap-2">
          {hasUnread && unreadId ? (
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="pointer-events-auto h-8 gap-1 rounded-full border-glitch-accent/40 bg-glitch-bg/95 text-xs text-glitch-accent shadow-lg backdrop-blur"
              onClick={() => {
                document
                  .getElementById("unread-marker")
                  ?.scrollIntoView({ behavior: "smooth", block: "center" });
                jumpToMessage(unreadId);
              }}
            >
              <Bookmark className="size-3.5" aria-hidden />
              Last read
            </Button>
          ) : null}
          {showJump ? (
            <Button
              type="button"
              size="sm"
              className="pointer-events-auto h-8 gap-1 rounded-full bg-glitch-surface text-xs text-glitch-text shadow-lg"
              onClick={() =>
                bottomRef.current?.scrollIntoView({
                  behavior: "smooth",
                  block: "end",
                })
              }
            >
              <ArrowDown className="size-3.5" aria-hidden />
              Jump to latest
            </Button>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
