"use client";

import { Lock, X } from "lucide-react";
import { useEffect, useState } from "react";

import { MessageComposer } from "@/components/community/workspace/message-composer";
import { MessageReactions } from "@/components/community/workspace/message-reactions";
import { StatusBadge } from "@/components/community/status-badge";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import type {
  CommunityWorkspaceBundle,
  SampleMessage,
} from "@/data/community/types";
import {
  memberById,
  threadRepliesFor,
} from "@/data/community/workspace-fixtures";
import { findChannel } from "@/lib/community/channel-tree";
import { formatMessageTime } from "@/lib/community/message-layout";
import {
  canSendInThreads,
  hasCapability,
} from "@/lib/community/permissions";
import { useLiveThread } from "@/hooks/messaging/use-live-messaging";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { actorMemberId } from "@/lib/community/messaging-mutations";
import { isMessagingLive } from "@/lib/messaging/messaging-data-source";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function ThreadPanel({
  bundle,
  parent,
}: {
  bundle: CommunityWorkspaceBundle;
  parent: SampleMessage;
}) {
  const setOpen = useCommunityWorkspaceStore((s) => s.setOpenThreadId);
  const [isMobile, setIsMobile] = useState(false);

  useEffect(() => {
    const mq = window.matchMedia("(max-width: 1023px)");
    function sync() {
      setIsMobile(mq.matches);
    }
    sync();
    mq.addEventListener("change", sync);
    return () => mq.removeEventListener("change", sync);
  }, []);

  if (isMobile) {
    return (
      <Sheet open onOpenChange={(o) => !o && setOpen(null)}>
        <SheetContent
          side="bottom"
          className="h-[85vh] border-glitch-border bg-glitch-bg p-0"
        >
          <SheetHeader className="border-b border-glitch-border/70 px-4 py-3">
            <SheetTitle>Thread</SheetTitle>
          </SheetHeader>
          <ThreadBody bundle={bundle} parent={parent} />
        </SheetContent>
      </Sheet>
    );
  }

  return (
    <aside className="flex w-[320px] shrink-0 flex-col border-l border-glitch-border/80 bg-glitch-bg motion-safe:animate-in motion-safe:slide-in-from-right-2">
      <div className="flex items-center justify-between border-b border-glitch-border/70 px-3 py-3">
        <h2 className="font-display text-sm font-semibold text-glitch-text">
          Thread
        </h2>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-8 w-8 p-0"
          aria-label="Close thread"
          onClick={() => setOpen(null)}
        >
          <X className="size-4" />
        </Button>
      </div>
      <ThreadBody bundle={bundle} parent={parent} />
    </aside>
  );
}

function ThreadBody({
  bundle,
  parent,
}: {
  bundle: CommunityWorkspaceBundle;
  parent: SampleMessage;
}) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const patchThreadState = useCommunityWorkspaceStore((s) => s.patchThreadState);
  const liveBundle = useCommunityWorkspaceStore(
    (s) => s.bundles[bundle.communityId] ?? bundle,
  );
  const messagingLive = isMessagingLive();
  const can = useMessagingCan();
  const liveThread = useLiveThread(liveBundle.communityId, parent.id);
  const replies = threadRepliesFor(liveBundle, parent.id);
  const author = memberById(liveBundle, parent.authorId);
  const canReply = messagingLive ? can("SEND_IN_THREADS") : canSendInThreads(persona);
  const canManage = messagingLive ? can("MANAGE_THREADS") : hasCapability(persona, "MANAGE_THREADS");
  const thread = (liveBundle.threads ?? []).find(
    (t) => t.rootMessageId === parent.id,
  );
  const channel = findChannel(liveBundle, parent.channelId, () => true);
  // Live: a reply reopens an ARCHIVED thread (Messaging); only LOCKED blocks replies.
  const archived = thread?.state === "ARCHIVED";
  const locked = thread?.state === "LOCKED" || (!messagingLive && archived);
  // The creator may archive their own thread; everything else needs MANAGE_THREADS.
  const isCreator =
    Boolean(thread?.createdById) && thread?.createdById === actorMemberId(liveBundle, persona);
  const canArchiveOwn = messagingLive && isCreator && thread?.state === "OPEN";

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b border-glitch-border/50 px-3 py-2">
        {thread ? (
          <StatusBadge
            tone={
              thread.state === "OPEN"
                ? "ok"
                : thread.state === "LOCKED"
                  ? "warn"
                  : "neutral"
            }
          >
            {thread.state}
          </StatusBadge>
        ) : null}
        {!canManage && canArchiveOwn && thread ? (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="h-7 text-[10px]"
            onClick={() => patchThreadState(liveBundle.communityId, parent.id, "ARCHIVED")}
          >
            Archive
          </Button>
        ) : null}
        {canManage && thread ? (
          <>
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="h-7 gap-1 text-[10px]"
              onClick={() =>
                patchThreadState(
                  liveBundle.communityId,
                  parent.id,
                  thread.state === "LOCKED" ? "OPEN" : "LOCKED",
                )
              }
            >
              <Lock className="size-3" />
              {thread.state === "LOCKED" ? "Unlock" : "Lock"}
            </Button>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="h-7 text-[10px]"
              onClick={() =>
                patchThreadState(
                  liveBundle.communityId,
                  parent.id,
                  thread.state === "ARCHIVED" ? "OPEN" : "ARCHIVED",
                )
              }
            >
              {thread.state === "ARCHIVED" ? "Reopen" : "Archive"}
            </Button>
          </>
        ) : null}
      </div>

      <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-3 py-3 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
        <div className="rounded-xl border border-glitch-border/50 bg-glitch-surface/25 p-3">
          <div className="flex items-baseline gap-2">
            <span className="text-sm font-medium text-glitch-text">
              {author?.displayName}
            </span>
            <time className="text-[11px] text-glitch-muted">
              {formatMessageTime(parent.createdAt)}
            </time>
          </div>
          <p className="mt-1 whitespace-pre-wrap text-sm leading-relaxed text-glitch-text/90">
            {parent.status === "DELETED" ? "Message deleted" : parent.body}
          </p>
          {parent.status !== "DELETED" ? (
            <MessageReactions
              communityId={liveBundle.communityId}
              messageId={parent.id}
              reactions={parent.reactions}
            />
          ) : null}
        </div>

        <p className="text-[11px] font-medium uppercase tracking-wide text-glitch-muted">
          {replies.length} {replies.length === 1 ? "reply" : "replies"}
        </p>
        {liveThread.loading ? (
          <p className="text-xs text-glitch-muted" role="status">
            Loading replies…
          </p>
        ) : null}
        {liveThread.error ? (
          <p className="text-xs text-glitch-muted" role="alert">
            {liveThread.error}
          </p>
        ) : null}

        {replies.length === 0 ? (
          <div className="rounded-xl border border-dashed border-glitch-border/60 bg-glitch-surface/15 px-4 py-6 text-center">
            <p className="text-sm text-glitch-text">No replies yet</p>
            <p className="mt-1 text-xs text-glitch-muted">
              {locked
                ? "Thread is locked — new replies disabled."
                : messagingLive
                  ? "Be the first to reply in this thread."
                  : "Be the first to continue this thread (local preview)."}
            </p>
          </div>
        ) : null}

        {replies.map((r) => {
          const a = memberById(liveBundle, r.authorId);
          return (
            <div key={r.id} className="flex gap-2.5">
              <span className="flex size-8 shrink-0 items-center justify-center rounded-full bg-glitch-surface text-[10px] font-semibold text-glitch-text">
                {a?.lettermark ?? "?"}
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex items-baseline gap-2">
                  <span className="text-sm font-medium text-glitch-text">
                    {a?.displayName}
                  </span>
                  <time className="text-[11px] text-glitch-muted">
                    {formatMessageTime(r.createdAt)}
                  </time>
                </div>
                <p className="mt-0.5 text-sm leading-relaxed text-glitch-text/90">
                  {r.body}
                </p>
              </div>
            </div>
          );
        })}
      </div>

      {channel && canReply && !locked ? (
        <>
          {messagingLive && archived ? (
            <p className="border-t border-glitch-border/70 px-3 pt-2 text-[11px] text-glitch-muted">
              This thread is archived — replying will reopen it.
            </p>
          ) : null}
          <MessageComposer
            channel={channel}
            communityId={liveBundle.communityId}
            threadRootId={parent.id}
          />
        </>
      ) : (
        <p className="border-t border-glitch-border/70 px-3 py-3 text-xs text-glitch-muted">
          {locked
            ? messagingLive
              ? "Thread is locked — replies disabled."
              : "Thread is locked or archived — replies disabled (local)."
            : "Cannot reply in this thread."}
        </p>
      )}
    </div>
  );
}
