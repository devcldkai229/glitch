"use client";

import { CornerUpRight, MessagesSquare } from "lucide-react";
import { useAppSession } from "@/hooks/use-app-session";

import { UserAvatar } from "@/components/common/user-avatar";
import { DecoratedAvatar, NameplateBanner, useNameplate } from "@/components/cosmetics/decorations";
import { StatusBadge } from "@/components/community/status-badge";
import { MessageAttachments } from "@/components/community/workspace/message-attachments";
import { MemberProfilePopover } from "@/components/community/workspace/member-profile-popover";
import { MessageHoverActions } from "@/components/community/workspace/message-hover-actions";
import { HiddenMessageNote } from "@/components/moderation/hidden-message-note";
import { MessageTranslation } from "@/components/interpreter/message-translate";
import { AssistantAvatar, AssistantReplyActions } from "@/components/qa/assistant-reply";
import { MessageReactions } from "@/components/community/workspace/message-reactions";
import { MessageSticker } from "@/components/community/workspace/message-sticker";
import { RichMessageContent, type MentionContext } from "@/components/community/workspace/rich-message-content";
import { Button } from "@/components/ui/button";
import type { CommunityWorkspaceBundle, SampleMessage } from "@/data/community/types";
import { useFormat, useT } from "@/i18n/provider";
import { mentionsToPlainText } from "@/lib/community/mentions";
import { memberById } from "@/lib/community/workspace-selectors";
import { isAssistantMessage } from "@/lib/qa/assistant";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

const TIME: Intl.DateTimeFormatOptions = { hour: "numeric", minute: "2-digit" };

/**
 * One message row. A group head shows avatar + name; continuation rows align
 * to the same content column (no extra indent) and reveal their time in the
 * avatar gutter on hover. Spacing is tight inside a group and opens up
 * between groups, so conversations read as conversations.
 */
export function MessageGroup({
  bundle,
  message,
  showHeader,
  announcement,
  online,
}: {
  bundle: CommunityWorkspaceBundle;
  message: SampleMessage;
  showHeader: boolean;
  announcement?: boolean;
  /** Author presence (realtime), when known. */
  online?: boolean;
}) {
  const t = useT();
  const fmt = useFormat();
  const setThread = useCommunityWorkspaceStore((s) => s.setOpenThreadId);
  const openThreadOnMessage = useCommunityWorkspaceStore((s) => s.openThreadOnMessage);
  const retrySend = useCommunityWorkspaceStore((s) => s.retrySend);
  const highlightMessageId = useCommunityWorkspaceStore((s) => s.highlightMessageId);
  const { data: session } = useAppSession();

  // GLITCH Assistant (AI-3) has no member profile: fixed name, label and avatar.
  const assistant = isAssistantMessage(message);
  const author = assistant ? undefined : memberById(bundle, message.authorId);
  const authorName = assistant ? t("qa.assistantName") : (author?.displayName ?? t("workspace.member"));
  const deleted = message.status === "DELETED";
  const highlighted = highlightMessageId === message.id;
  const meId = session?.userId;
  const mentionsMe = Boolean(meId && message.mentions?.includes(meId));
  const head = showHeader || announcement || Boolean(message.replyTo);
  // A nameplate frames the group's avatar + name as a banner; the body stays plain below.
  const equipped = useNameplate(deleted || assistant ? null : message.authorId);
  const plate = head && !deleted ? equipped : undefined;
  const mentionContext: MentionContext = {
    nameOf: (id) => memberById(bundle, id)?.displayName,
    meId,
  };
  const time = fmt.date(message.createdAt, TIME);
  const fullTime = fmt.dateTime(message.createdAt);
  const participants = threadParticipants(bundle, message);

  return (
    <article
      id={`msg-${message.id}`}
      className={cn(
        "group relative grid grid-cols-[40px_minmax(0,1fr)] gap-x-3 px-4 motion-safe:transition-colors motion-safe:duration-150 sm:px-5",
        "hover:bg-glitch-surface/40",
        head ? "mt-3 pt-1 pb-0.5" : "py-px",
        announcement && "mx-3 mt-4 rounded-2xl border border-glitch-border/50 bg-glitch-surface/25 px-4 py-3 sm:mx-5",
        message.pinned && announcement && "ring-1 ring-glitch-accent/35",
        mentionsMe && !deleted && "bg-glitch-mention/[0.07] shadow-[inset_2px_0_0_var(--glitch-mention)] hover:bg-glitch-mention/10",
        highlighted && "bg-glitch-accent/8 ring-1 ring-glitch-accent/45 motion-safe:duration-300",
        message.sendState === "FAILED" && "opacity-80",
      )}
    >
      {!deleted && !message.redacted ? (
        <MessageHoverActions
          communityId={bundle.communityId}
          message={message}
          hasThread={Boolean(message.threadReplyCount)}
        />
      ) : null}

      {message.replyTo ? (
        <ReplyContext
          bundle={bundle}
          excerpt={message.replyTo.excerpt}
          targetId={message.replyTo.id}
          targetSeq={message.replyTo.seq}
          channelId={message.channelId}
          nameOf={mentionContext.nameOf}
        />
      ) : null}

      {plate ? (
        <NameplateBanner plate={plate} className="col-span-2 mb-1">
          <MemberProfilePopover member={author} online={online}>
            <DecoratedAvatar userId={message.authorId} size={28}>
              <UserAvatar
                name={authorName}
                dicebearSeed={author?.avatarSeed}
                size="sm"
                status={online === undefined ? undefined : online ? "online" : "offline"}
              />
            </DecoratedAvatar>
          </MemberProfilePopover>
          <div className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5 leading-5">
            <MemberProfilePopover member={author} online={online}>
              <span
                className={cn(
                  "cursor-pointer text-sm font-semibold text-white underline-offset-2 drop-shadow-sm hover:underline",
                  announcement && "font-display",
                )}
              >
                {authorName}
              </span>
            </MemberProfilePopover>
            {author?.roleLabel ? (
              <span className="rounded bg-black/25 px-1 text-[10px] font-semibold tracking-wide text-white/90 uppercase">
                {author.roleLabel}
              </span>
            ) : null}
            <time className="text-[11px] tabular-nums text-white/70" dateTime={message.createdAt} title={fullTime}>
              {time}
            </time>
            {message.pinned ? <StatusBadge tone="accent">{t("workspace.pinned")}</StatusBadge> : null}
            {message.sendState === "PENDING" ? <StatusBadge>{t("workspace.pending")}</StatusBadge> : null}
            {message.sendState === "FAILED" ? <StatusBadge tone="danger">{t("workspace.failed")}</StatusBadge> : null}
          </div>
        </NameplateBanner>
      ) : null}

      <div>
        {head && assistant ? (
          <AssistantAvatar className="mt-0.5" />
        ) : head && !plate ? (
          <MemberProfilePopover member={author} online={online}>
            <DecoratedAvatar userId={message.authorId} size={40} className="mt-0.5">
              <UserAvatar
                name={authorName}
                dicebearSeed={author?.avatarSeed}
                size="md"
                status={online === undefined ? undefined : online ? "online" : "offline"}
              />
            </DecoratedAvatar>
          </MemberProfilePopover>
        ) : head ? null : (
          <time
            className="block pt-[3px] text-right text-[10px] leading-5 tabular-nums text-glitch-muted opacity-0 group-hover:opacity-100 max-sm:hidden"
            dateTime={message.createdAt}
            title={fullTime}
          >
            {time}
          </time>
        )}
      </div>

      <div className="min-w-0">
        {head && !plate ? (
          <div className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5 leading-5">
            <MemberProfilePopover member={author} online={online}>
              <span
                className={cn(
                  "cursor-pointer text-[15px] font-semibold text-glitch-text underline-offset-2 hover:underline",
                  announcement && "font-display text-base",
                )}
              >
                {authorName}
              </span>
            </MemberProfilePopover>
            {author?.roleLabel ? (
              <span className="rounded bg-glitch-accent/15 px-1 text-[10px] font-semibold tracking-wide text-glitch-accent uppercase">
                {author.roleLabel}
              </span>
            ) : null}
            {assistant ? (
              <span className="rounded bg-glitch-accent/15 px-1 text-[10px] font-semibold tracking-wide text-glitch-accent">
                {t("qa.aiBadge")}
              </span>
            ) : null}
            <time className="text-[11px] tabular-nums text-glitch-muted" dateTime={message.createdAt} title={fullTime}>
              {time}
            </time>
            {message.pinned ? <StatusBadge tone="accent">{t("workspace.pinned")}</StatusBadge> : null}
            {message.sendState === "PENDING" ? <StatusBadge>{t("workspace.pending")}</StatusBadge> : null}
            {message.sendState === "FAILED" ? <StatusBadge tone="danger">{t("workspace.failed")}</StatusBadge> : null}
            {message.sendState === "LOCAL" && message.clientMessageId?.startsWith("cli-") ? (
              <span className="rounded bg-glitch-surface px-1 text-[10px] text-glitch-muted">
                {t("workspace.draftPreview")}
              </span>
            ) : null}
          </div>
        ) : null}

        {deleted ? (
          <p className="text-sm italic text-glitch-muted">{t("workspace.messageDeleted")}</p>
        ) : message.redacted ? (
          <HiddenMessageNote channelId={message.channelId} messageId={message.id} moderationState={message.moderationState} redacted own={false} />
        ) : (
          <>
            {message.sticker ? <MessageSticker sticker={message.sticker} /> : null}
            <RichMessageContent
              message={message}
              announcement={announcement}
              mentionContext={mentionContext}
              trailing={
                message.editedAt ? (
                  <span className="ml-1 text-[10px] text-glitch-muted" title={fmt.dateTime(message.editedAt)}>
                    {t("workspace.edited")}
                  </span>
                ) : null
              }
            />
            <HiddenMessageNote
              channelId={message.channelId}
              messageId={message.id}
              moderationState={message.moderationState}
              own={message.authorId === meId}
            />
            {assistant ? <AssistantReplyActions questionId={message.replyTo?.id} /> : null}
            {message.body && !message.sendState ? (
              <MessageTranslation
                channelId={message.channelId}
                messageId={message.id}
                body={message.body}
                editedAt={message.editedAt}
              />
            ) : null}
          </>
        )}

        {deleted ? null : (
          <>
            <MessageAttachments attachments={message.attachments} large={announcement} />
            <MessageReactions communityId={bundle.communityId} messageId={message.id} reactions={message.reactions} />
          </>
        )}

        {message.sendState === "FAILED" ? (
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="mt-1.5 h-7 text-xs"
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
            className="mt-1.5 flex w-full max-w-md items-center gap-2 rounded-lg border border-glitch-border/60 bg-glitch-surface/40 px-2.5 py-1.5 text-left text-xs motion-safe:transition-colors hover:border-glitch-accent/40 hover:bg-glitch-surface/70"
          >
            <MessagesSquare className="size-3.5 shrink-0 text-glitch-accent" aria-hidden />
            <span className="flex -space-x-1.5">
              {participants.map((p) => (
                <UserAvatar key={p.id} name={p.name} dicebearSeed={p.seed} size="xs" className="ring-2 ring-glitch-bg" />
              ))}
            </span>
            <span className="font-semibold text-glitch-accent">
              {t("workspace.replies", { count: message.threadReplyCount })}
            </span>
            <span className="truncate text-glitch-muted">{t("workspace.viewThread")}</span>
          </button>
        ) : null}
      </div>
    </article>
  );
}

/** One-line reply context above the head row, with a curved connector into the avatar column. */
function ReplyContext({
  bundle,
  excerpt,
  targetId,
  targetSeq,
  channelId,
  nameOf,
}: {
  bundle: CommunityWorkspaceBundle;
  excerpt: string | undefined;
  targetId: string;
  targetSeq: number;
  channelId: string;
  nameOf: (id: string) => string | undefined;
}) {
  const t = useT();
  const target = bundle.messages.find((m) => m.id === targetId);
  const targetAuthor = target ? memberById(bundle, target.authorId) : undefined;
  const text = excerpt ? mentionsToPlainText(excerpt, nameOf) : t("workspace.originalMessage");
  return (
    <>
      <span aria-hidden className="relative">
        <span className="absolute top-2.5 right-0 left-[19px] h-2.5 rounded-tl-lg border-t-2 border-l-2 border-glitch-border" />
      </span>
      <button
        type="button"
        className="mb-0.5 flex min-w-0 items-center gap-1.5 text-left text-[13px] text-glitch-muted hover:text-glitch-text"
        onClick={() =>
          void useCommunityWorkspaceStore.getState().revealMessage(bundle.communityId, channelId, targetId, targetSeq)
        }
      >
        <CornerUpRight className="size-3 shrink-0 opacity-70" aria-hidden />
        {targetAuthor ? (
          <span className="shrink-0 font-medium text-glitch-text/85">@{targetAuthor.displayName}</span>
        ) : (
          <span className="shrink-0 font-medium text-glitch-text/85">{t("workspace.reply")}</span>
        )}
        <span className="truncate">{text}</span>
      </button>
    </>
  );
}

function threadParticipants(bundle: CommunityWorkspaceBundle, message: SampleMessage) {
  const ids = [
    ...new Set(bundle.threadReplies.filter((r) => r.parentMessageId === message.id).map((r) => r.authorId)),
  ].slice(0, 3);
  return ids.map((id) => {
    const m = memberById(bundle, id);
    return { id, name: m?.displayName ?? "?", seed: m?.avatarSeed };
  });
}
