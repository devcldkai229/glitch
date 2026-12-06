"use client";

import { AtSign } from "lucide-react";
import { useSession } from "next-auth/react";

import { UserAvatar } from "@/components/common/user-avatar";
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
import { useT } from "@/i18n/provider";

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
  const t = useT();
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
  const { data: session } = useSession();
  const mentionsMe = Boolean(session?.userId && message.mentions?.includes(session.userId));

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
        mentionsMe && !deleted && "border-l-2 border-glitch-mention bg-glitch-mention/8 hover:bg-glitch-mention/12",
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
          <UserAvatar
            className="mt-0.5"
            name={author?.displayName ?? t("workspace.member")}
            dicebearSeed={author?.avatarSeed}
            size={announcement ? "md" : "sm"}
          />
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
                {author?.displayName ?? t("workspace.member")}
              </span>
              {author?.roleLabel === "Moderator" ? (
                <span className="rounded bg-glitch-accent/15 px-1 text-[10px] font-medium text-glitch-accent">
                  {t("workspace.mod")}
                </span>
              ) : null}
              <time
                className="text-[11px] tabular-nums text-glitch-muted"
                dateTime={message.createdAt}
              >
                {formatMessageTime(message.createdAt)}
              </time>
              {mentionsMe && !deleted ? (
                <span className="inline-flex items-center gap-0.5 rounded-full bg-glitch-mention/15 px-1.5 text-[10px] font-semibold text-glitch-mention">
                  <AtSign className="size-3" aria-hidden /> You
                </span>
              ) : null}
              {message.editedAt && !deleted ? (
                <span className="text-[10px] text-glitch-muted">{t("workspace.edited")}</span>
              ) : null}
              {message.pinned ? (
                <StatusBadge tone="accent">{t("workspace.pinned")}</StatusBadge>
              ) : null}
              {message.sendState === "PENDING" ? (
                <StatusBadge>{t("workspace.pending")}</StatusBadge>
              ) : null}
              {message.sendState === "FAILED" ? (
                <StatusBadge tone="danger">{t("workspace.failed")}</StatusBadge>
              ) : null}
              {message.sendState === "LOCAL" &&
              message.clientMessageId?.startsWith("cli-") ? (
                <span className="rounded bg-glitch-surface px-1 text-[10px] text-glitch-muted">
                  {t("workspace.draftPreview")}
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
              <span className="font-medium text-glitch-text/85">{t("workspace.reply")}</span>
              {" · "}
              {message.replyTo.excerpt || t("workspace.originalMessage")}
            </button>
          ) : null}

          {deleted ? (
            <p className="mt-0.5 rounded-md border border-dashed border-glitch-border/50 bg-glitch-surface/20 px-2.5 py-1.5 text-sm italic text-glitch-muted">
              {t("workspace.messageDeleted")}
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
              {t("workspace.retrySend")}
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
              {t("workspace.replies", { count: message.threadReplyCount })}
              <span className="text-glitch-muted">· {t("workspace.viewThread")}</span>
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
