"use client";

import { StatusBadge } from "@/components/community/status-badge";
import { MessageAttachments } from "@/components/community/workspace/message-attachments";
import { MessageHoverActions } from "@/components/community/workspace/message-hover-actions";
import { MessageReactions } from "@/components/community/workspace/message-reactions";
import { RichMessageContent } from "@/components/community/workspace/rich-message-content";
import { Button } from "@/components/ui/button";
import type {
  CommunityWorkspaceBundle,
  SampleMessage,
} from "@/data/community/types";
import { memberById } from "@/data/community/workspace-fixtures";
import { formatMessageTime } from "@/lib/community/message-layout";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function MessageGroup({
  bundle,
  message,
  showHeader,
  announcement,
}: {
  bundle: CommunityWorkspaceBundle;
  message: SampleMessage;
  showHeader: boolean;
  announcement?: boolean;
}) {
  const setThread = useCommunityWorkspaceStore((s) => s.setOpenThreadId);
  const openThreadOnMessage = useCommunityWorkspaceStore(
    (s) => s.openThreadOnMessage,
  );
  const retrySend = useCommunityWorkspaceStore((s) => s.retrySend);
  const highlightMessageId = useCommunityWorkspaceStore(
    (s) => s.highlightMessageId,
  );
  const author = memberById(bundle, message.authorId);
  const participants = threadParticipantMarks(bundle, message);
  const deleted = message.status === "DELETED";
  const highlighted = highlightMessageId === message.id;

  return (
    <article
      id={`msg-${message.id}`}
      className={cn(
        "group relative mx-auto max-w-3xl rounded-lg px-2 py-0.5 motion-safe:transition-colors motion-safe:duration-200",
        "hover:bg-glitch-surface/30",
        announcement &&
          "max-w-2xl rounded-2xl border border-glitch-border/50 bg-glitch-surface/20 px-4 py-4 hover:bg-glitch-surface/30",
        message.pinned && announcement && "ring-1 ring-glitch-accent/35",
        !showHeader && !announcement && "pl-[3.25rem]",
        highlighted &&
          "bg-glitch-accent/8 ring-1 ring-glitch-accent/45 motion-safe:duration-300",
        message.sendState === "FAILED" && "opacity-80",
      )}
    >
      {!deleted ? (
        <MessageHoverActions
          communityId={bundle.communityId}
          message={message}
          hasThread={Boolean(message.threadReplyCount)}
        />
      ) : null}
      <div className={cn("flex items-start gap-3", announcement && "gap-4")}>
        {showHeader || announcement ? (
          <span
            className={cn(
              "mt-0.5 flex shrink-0 items-center justify-center rounded-full bg-gradient-to-br from-glitch-surface to-[#151a22] font-display text-xs font-semibold text-glitch-text ring-1 ring-glitch-border/70",
              announcement ? "size-10 text-sm" : "size-9",
            )}
            aria-hidden
          >
            {author?.lettermark ?? "?"}
          </span>
        ) : (
          <time
            className="absolute top-1.5 left-2 w-10 text-right text-[10px] tabular-nums text-glitch-muted opacity-0 motion-safe:transition-opacity group-hover:opacity-100 max-sm:opacity-100"
            dateTime={message.createdAt}
          >
            {formatMessageTime(message.createdAt)}
          </time>
        )}
        <div className="min-w-0 flex-1 py-0.5">
          {showHeader || announcement ? (
            <div className="flex flex-wrap items-baseline gap-2">
              <span
                className={cn(
                  "text-sm font-semibold text-glitch-text",
                  announcement && "font-display text-base",
                )}
              >
                {author?.displayName ?? "Member"}
              </span>
              {author?.roleLabel === "Moderator" ? (
                <span className="rounded bg-glitch-accent/15 px-1 text-[10px] font-medium text-glitch-accent">
                  Mod
                </span>
              ) : null}
              <time
                className="text-[11px] tabular-nums text-glitch-muted"
                dateTime={message.createdAt}
              >
                {formatMessageTime(message.createdAt)}
              </time>
              {message.editedAt && !deleted ? (
                <span className="text-[10px] text-glitch-muted">(edited)</span>
              ) : null}
              {message.pinned ? (
                <StatusBadge tone="accent">Pinned</StatusBadge>
              ) : null}
              {message.sendState === "PENDING" ? (
                <StatusBadge>Pending</StatusBadge>
              ) : null}
              {message.sendState === "FAILED" ? (
                <StatusBadge tone="danger">Failed</StatusBadge>
              ) : null}
              {message.sendState === "LOCAL" &&
              message.clientMessageId?.startsWith("cli-") ? (
                <span className="rounded bg-glitch-surface px-1 text-[10px] text-glitch-muted">
                  Local preview
                </span>
              ) : null}
            </div>
          ) : null}

          {message.replyTo ? (
            <button
              type="button"
              className="mb-1.5 w-full rounded-md border-l-2 border-glitch-accent/55 bg-glitch-surface/30 px-2.5 py-1.5 text-left text-xs text-glitch-muted motion-safe:transition-colors hover:bg-glitch-surface/45"
              onClick={() =>
                useCommunityWorkspaceStore
                  .getState()
                  .jumpToMessage(message.replyTo!.id)
              }
            >
              <span className="font-medium text-glitch-text/85">Reply</span>
              {" · "}
              {message.replyTo.excerpt || "Original message"}
            </button>
          ) : null}

          {deleted ? (
            <p className="mt-0.5 rounded-md border border-dashed border-glitch-border/50 bg-glitch-surface/20 px-2.5 py-1.5 text-sm italic text-glitch-muted">
              Message deleted
            </p>
          ) : (
            <>
              <RichMessageContent
                message={message}
                announcement={announcement}
              />
              <MessageAttachments
                attachments={message.attachments}
                large={announcement}
              />
              <MessageReactions
                communityId={bundle.communityId}
                messageId={message.id}
                reactions={message.reactions}
              />
            </>
          )}

          {message.sendState === "FAILED" ? (
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="mt-2 h-7 text-xs"
              onClick={() => retrySend(bundle.communityId, message.id)}
            >
              Retry send
            </Button>
          ) : null}

          {message.threadReplyCount ? (
            <button
              type="button"
              onClick={() => {
                openThreadOnMessage(bundle.communityId, message.id);
                setThread(message.id);
              }}
              className="mt-2 inline-flex items-center gap-2 rounded-lg px-1.5 py-1 text-xs font-medium text-glitch-accent motion-safe:transition-colors hover:bg-glitch-accent/10"
            >
              <span className="flex -space-x-1.5">
                {participants.map((p) => (
                  <span
                    key={p}
                    className="flex size-5 items-center justify-center rounded-full bg-glitch-surface text-[9px] font-semibold text-glitch-text ring-1 ring-glitch-bg"
                  >
                    {p}
                  </span>
                ))}
              </span>
              {message.threadReplyCount}{" "}
              {message.threadReplyCount === 1 ? "reply" : "replies"}
              <span className="text-glitch-muted">· View thread</span>
            </button>
          ) : null}
        </div>
      </div>
    </article>
  );
}

function threadParticipantMarks(
  bundle: CommunityWorkspaceBundle,
  message: SampleMessage,
): string[] {
  const replies = bundle.threadReplies.filter(
    (t) => t.parentMessageId === message.id,
  );
  const ids = [...new Set(replies.map((r) => r.authorId))].slice(0, 3);
  return ids.map((id) => memberById(bundle, id)?.lettermark ?? "?");
}
