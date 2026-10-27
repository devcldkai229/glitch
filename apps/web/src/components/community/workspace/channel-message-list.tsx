"use client";

import { MessageSquare } from "lucide-react";
import { useEffect, useRef } from "react";

import { MessageGroup } from "@/components/community/workspace/message-group";
import type {
  CommunityWorkspaceBundle,
  SampleMessage,
} from "@/data/community/types";
import { buildMessageListItems } from "@/lib/community/message-layout";
import { cn } from "@/lib/utils";

export function ChannelMessageList({
  bundle,
  messages,
  announcement,
}: {
  bundle: CommunityWorkspaceBundle;
  messages: SampleMessage[];
  announcement?: boolean;
}) {
  const bottomRef = useRef<HTMLDivElement>(null);
  const items = buildMessageListItems(messages);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ block: "end" });
  }, [messages.length, bundle.communityId]);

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
    <div
      className={cn(
        "flex-1 space-y-0.5 overflow-y-auto px-2 py-3 [scrollbar-width:none] sm:px-3 [&::-webkit-scrollbar]:hidden",
        announcement && "space-y-4 px-3 sm:px-5",
      )}
    >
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
  );
}
