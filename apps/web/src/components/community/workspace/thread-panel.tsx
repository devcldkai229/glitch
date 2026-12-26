"use client";

import { UserAvatar } from "@/components/common/user-avatar";
import { MessageSticker } from "@/components/community/workspace/message-sticker";
import { MessageAttachments } from "@/components/community/workspace/message-attachments";
import { Lock, X } from "lucide-react";
import { useEffect, useState } from "react";

import { MessageComposer } from "@/components/community/workspace/message-composer";
import { MessageReactions } from "@/components/community/workspace/message-reactions";
import { HiddenMessageNote } from "@/components/moderation/hidden-message-note";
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
} from "@/lib/community/workspace-selectors";
import { findChannel } from "@/lib/community/channel-tree";
import { formatMessageTime } from "@/lib/community/message-layout";
import {
} from "@/lib/community/permissions";
import { useLiveThread } from "@/hooks/messaging/use-live-messaging";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { actorMemberId } from "@/lib/community/messaging-mutations";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { useT } from "@/i18n/provider";

export function ThreadPanel({
  bundle,
  parent,
}: {
  bundle: CommunityWorkspaceBundle;
  parent: SampleMessage;
}) {
  const t = useT();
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
            <SheetTitle>{t("workspace.thread")}</SheetTitle>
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
          {t("workspace.thread")}
        </h2>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-8 w-8 p-0"
          aria-label={t("workspace.closeThread")}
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
  const t = useT();
  const patchThreadState = useCommunityWorkspaceStore((s) => s.patchThreadState);
  const liveBundle = useCommunityWorkspaceStore(
    (s) => s.bundles[bundle.communityId] ?? bundle,
  );
  const can = useMessagingCan();
  const liveThread = useLiveThread(liveBundle.communityId, parent.id);
  const replies = threadRepliesFor(liveBundle, parent.id);
  const author = memberById(liveBundle, parent.authorId);
  const meId = actorMemberId(liveBundle);
  const canReply = can("SEND_IN_THREADS");
  const canManage = can("MANAGE_THREADS");
  const thread = (liveBundle.threads ?? []).find(
    (t) => t.rootMessageId === parent.id,
  );
  const channel = findChannel(liveBundle, parent.channelId, () => true);
  // A reply reopens an ARCHIVED thread (Messaging); only LOCKED blocks replies.
  const archived = thread?.state === "ARCHIVED";
  const locked = thread?.state === "LOCKED";
  // The creator may archive their own thread; everything else needs MANAGE_THREADS.
  const isCreator =
    Boolean(thread?.createdById) && thread?.createdById === actorMemberId(liveBundle);
  const canArchiveOwn = isCreator && thread?.state === "OPEN";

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
            {t(`workspace.threadState.${thread.state}`)}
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
            {t("workspace.archive")}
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
              {thread.state === "LOCKED" ? t("workspace.unlock") : t("workspace.lock")}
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
              {thread.state === "ARCHIVED" ? t("workspace.reopen") : t("workspace.archive")}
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
          {parent.status === "DELETED" || parent.body ? (
            <p className="mt-1 whitespace-pre-wrap text-sm leading-relaxed text-glitch-text/90">
              {parent.status === "DELETED" ? t("workspace.messageDeleted") : parent.body}
            </p>
          ) : null}
          {parent.status !== "DELETED" ? (
            <HiddenMessageNote
              channelId={parent.channelId}
              messageId={parent.id}
              moderationState={parent.moderationState}
              redacted={parent.redacted}
              own={parent.authorId === meId}
            />
          ) : null}
          {parent.status !== "DELETED" && parent.sticker ? <MessageSticker sticker={parent.sticker} size="sm" /> : null}
          {parent.status !== "DELETED" ? <MessageAttachments attachments={parent.attachments} /> : null}
          {parent.status !== "DELETED" ? (
            <MessageReactions
              communityId={liveBundle.communityId}
              messageId={parent.id}
              reactions={parent.reactions}
            />
          ) : null}
        </div>

        <p className="text-[11px] font-medium uppercase tracking-wide text-glitch-muted">
          {t("workspace.replies", { count: replies.length })}
        </p>
        {liveThread.loading ? (
          <p className="text-xs text-glitch-muted" role="status">
            {t("workspace.loadingReplies")}
          </p>
        ) : null}
        {liveThread.error ? (
          <p className="text-xs text-glitch-muted" role="alert">
            {liveThread.error}
          </p>
        ) : null}

        {replies.length === 0 ? (
          <div className="rounded-xl border border-dashed border-glitch-border/60 bg-glitch-surface/15 px-4 py-6 text-center">
            <p className="text-sm text-glitch-text">{t("workspace.noReplies")}</p>
            <p className="mt-1 text-xs text-glitch-muted">
              {locked ? t("workspace.lockedNoReplies") : t("workspace.beFirst")}
            </p>
          </div>
        ) : null}

        {replies.map((r) => {
          const a = memberById(liveBundle, r.authorId);
          return (
            <div key={r.id} className="flex gap-2.5">
              <UserAvatar name={a?.displayName ?? "?"} dicebearSeed={a?.avatarSeed} size="sm" />
              <div className="min-w-0 flex-1">
                <div className="flex items-baseline gap-2">
                  <span className="text-sm font-medium text-glitch-text">
                    {a?.displayName}
                  </span>
                  <time className="text-[11px] text-glitch-muted">
                    {formatMessageTime(r.createdAt)}
                  </time>
                </div>
                {r.body ? (
                  <p className="mt-0.5 whitespace-pre-wrap text-sm leading-relaxed text-glitch-text/90">{r.body}</p>
                ) : null}
                <HiddenMessageNote
                  channelId={parent.channelId}
                  messageId={r.id}
                  moderationState={r.moderationState}
                  redacted={r.redacted}
                  own={r.authorId === meId}
                />
                {r.sticker ? <MessageSticker sticker={r.sticker} size="sm" /> : null}
                {r.attachments?.length ? <MessageAttachments attachments={r.attachments} /> : null}
              </div>
            </div>
          );
        })}
      </div>

      {channel && canReply && !locked ? (
        <>
          {archived ? (
            <p className="border-t border-glitch-border/70 px-3 pt-2 text-[11px] text-glitch-muted">
              {t("workspace.archivedReopen")}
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
          {locked ? t("workspace.lockedReplies") : t("workspace.cannotReply")}
        </p>
      )}
    </div>
  );
}
