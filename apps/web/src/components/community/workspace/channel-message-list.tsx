"use client";

import { ArrowDown, MessageSquare } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { MessageGroup } from "@/components/community/workspace/message-group";
import { Button } from "@/components/ui/button";
import type {
  CommunityWorkspaceBundle,
  SampleMessage,
} from "@/data/community/types";
import { buildMessageListItems } from "@/lib/community/message-layout";
import { cn } from "@/lib/utils";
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
  const simulatedOffline = useCommunityWorkspaceStore((s) => s.simulatedOffline);
  const [showJump, setShowJump] = useState(false);
  const items = buildMessageListItems(messages);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ block: "end" });
  }, [channelId, bundle.communityId]);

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
          This channel is quiet. When Messaging is wired, conversation starts
          here. Composer drafts stay local.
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
        <div className="flex justify-center px-3 pb-2">
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 text-[11px] text-glitch-muted"
            disabled={simulatedOffline}
            title={
              simulatedOffline
                ? "Simulated offline — gap/backfill blocked"
                : "Prepend older fixture page (in-memory)"
            }
            onClick={() => prependOlder(communityId, channelId)}
          >
            {simulatedOffline
              ? "Gap — reconnect to backfill (sim)"
              : "Load older (local)"}
          </Button>
        </div>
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
                className="flex items-center gap-3 px-3 py-2"
                role="separator"
              >
                <span className="h-px flex-1 bg-glitch-accent/50" />
                <span className="text-[11px] font-semibold uppercase tracking-wide text-glitch-accent">
                  New messages
                </span>
                <span className="h-px flex-1 bg-glitch-accent/50" />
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
      {showJump ? (
        <Button
          type="button"
          size="sm"
          className="absolute bottom-3 left-1/2 z-10 h-8 -translate-x-1/2 gap-1 rounded-full bg-glitch-surface text-xs text-glitch-text shadow-lg"
          onClick={() =>
            bottomRef.current?.scrollIntoView({
              behavior: "smooth",
              block: "end",
            })
          }
        >
          <ArrowDown className="size-3.5" aria-hidden />
          Latest
        </Button>
      ) : null}
    </div>
  );
}
