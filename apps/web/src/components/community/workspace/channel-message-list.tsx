"use client";

import { ArrowDown, Bookmark, MessageSquare } from "lucide-react";
import { Fragment, useEffect, useRef, useState } from "react";

import { MessageGroup } from "@/components/community/workspace/message-group";
import { QaSuggestionCard } from "@/components/qa/qa-suggestion-card";
import { useQaSuggestions } from "@/components/qa/use-qa-suggestions";
import { Button } from "@/components/ui/button";
import type { CommunityWorkspaceBundle, SampleMessage } from "@/data/community/types";
import { usePresence } from "@/hooks/use-presence";
import { buildMessageListItems, findUnreadBoundaryMessageId } from "@/lib/community/message-layout";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { useT } from "@/i18n/provider";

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
  const t = useT();
  const bottomRef = useRef<HTMLDivElement>(null);
  const scrollerRef = useRef<HTMLDivElement>(null);
  const prependOlder = useCommunityWorkspaceStore((s) => s.prependOlderPage);
  const jumpToMessage = useCommunityWorkspaceStore((s) => s.jumpToMessage);
  const hasMoreBefore = useCommunityWorkspaceStore(
    (s) => s.bundles[communityId]?.hasMoreBefore?.[channelId],
  );
  const [showJump, setShowJump] = useState(false);
  const items = buildMessageListItems(messages);
  // Presence for the authors on screen (capped server-side at 100 ids).
  const presence = usePresence(messages.map((m) => m.authorId));
  const unreadId = findUnreadBoundaryMessageId(messages);
  const hasUnread = items.some((i) => i.kind === "unread");
  const qa = useQaSuggestions(channelId);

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
          {t("workspace.emptyTitle")}
        </p>
        <p className="mt-1 max-w-sm text-sm text-glitch-muted">
          {t("workspace.emptyBody")}
        </p>
      </div>
    );
  }

  return (
    <div className="relative flex min-h-0 flex-1 flex-col">
      <div
        ref={scrollerRef}
        className={cn(
          "flex-1 overflow-y-auto pt-2 pb-4 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden",
        )}
      >
        {hasMoreBefore === false ? (
          <p className="px-3 pb-2 text-center text-[11px] text-glitch-muted">
            {t("workspace.beginning")}
          </p>
        ) : (
        <div className="flex justify-center px-3 pb-2">
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 text-[11px] text-glitch-muted"
            title={t("workspace.loadOlderHint")}
            onClick={() => prependOlder(communityId, channelId)}
          >
            {t("workspace.loadOlder")}
          </Button>
        </div>
        )}
        {items.map((item) => {
          if (item.kind === "date") {
            return (
              <div key={item.id} className="mt-5 mb-1 flex items-center gap-3 px-4 sm:px-5" role="separator">
                <span className="h-px flex-1 bg-glitch-border/70" />
                <span className="rounded-full border border-glitch-border/70 px-2.5 py-0.5 text-[11px] font-semibold text-glitch-muted">
                  {item.label}
                </span>
                <span className="h-px flex-1 bg-glitch-border/70" />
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
                  {t("workspace.newMessages")}
                </span>
                <span className="h-px flex-1 bg-glitch-accent/55" />
              </div>
            );
          }
          const suggestion = qa.byMessage.get(item.message.id);
          return (
            <Fragment key={item.message.id}>
              <MessageGroup
                bundle={bundle}
                message={item.message}
                showHeader={item.showHeader}
                announcement={announcement}
                online={presence[item.message.authorId]}
              />
              {suggestion && item.message.status !== "DELETED" ? (
                <QaSuggestionCard suggestion={suggestion} onDone={qa.hide} />
              ) : null}
            </Fragment>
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
              {t("workspace.lastRead")}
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
              {t("workspace.jumpLatest")}
            </Button>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
