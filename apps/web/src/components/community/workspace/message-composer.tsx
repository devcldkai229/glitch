"use client";

import { useLayoutEffect, useRef, useState } from "react";
import { Paperclip, SendHorizontal, Smile, Sticker, X } from "lucide-react";

import { Button } from "@/components/ui/button";
import type {
  AttachmentDraft,
  ChannelNode,
} from "@/data/community/types";
import { OfflineDraftNotice } from "@/components/realtime/offline-draft-notice";
import {
  connectionBlocksSend,
  REACTION_EMOJI_PICKER,
} from "@/lib/community/messaging-connection";
import { canPublishAnnouncement } from "@/lib/community/permissions";
import { TypingIndicator } from "@/components/community/workspace/typing-indicator";
import { useT } from "@/i18n/provider";
import { useTypingNotifier } from "@/providers/realtime-provider";
import { encodeMentions } from "@/lib/community/mentions";
import { toMessageSticker } from "@/lib/stickers/stickers";
import { StickerPicker } from "@/components/community/workspace/sticker-picker";
import { cn } from "@/lib/utils";
import { isMessagingLiveQuota, quotaMessage } from "@/lib/messaging/quota";
import { attachmentTypeAllowed, MAX_FILES_PER_MESSAGE, uploadAttachment } from "@/lib/messaging/upload";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

const EMPTY_ATTACHMENT_DRAFTS: AttachmentDraft[] = [];

export function MessageComposer({
  channel,
  communityId,
  threadRootId,
}: {
  channel: ChannelNode;
  communityId: string;
  threadRootId?: string | null;
}) {
  const draftKey = threadRootId ?? channel.id;
  const draft = useCommunityWorkspaceStore(
    (s) =>
      (threadRootId
        ? s.threadDrafts[threadRootId]
        : s.drafts[channel.id]) ?? "",
  );
  const setDraft = useCommunityWorkspaceStore((s) => s.setDraft);
  const setThreadDraft = useCommunityWorkspaceStore((s) => s.setThreadDraft);
  const sendMessage = useCommunityWorkspaceStore((s) => s.sendMessage);
  const replyTargetId = useCommunityWorkspaceStore((s) => s.replyTargetId);
  const setReplyTargetId = useCommunityWorkspaceStore((s) => s.setReplyTargetId);
  const editTargetId = useCommunityWorkspaceStore((s) => s.editTargetId);
  const setEditTargetId = useCommunityWorkspaceStore((s) => s.setEditTargetId);
  const editMessage = useCommunityWorkspaceStore((s) => s.editMessage);
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const attachmentDrafts = useCommunityWorkspaceStore(
    (s) => s.attachmentDrafts[channel.id] ?? EMPTY_ATTACHMENT_DRAFTS,
  );
  const removeAttachmentDraft = useCommunityWorkspaceStore(
    (s) => s.removeAttachmentDraft,
  );
  const updateAttachmentDraft = useCommunityWorkspaceStore((s) => s.updateAttachmentDraft);
  const t = useT();
  const notifyTyping = useTypingNotifier();
  const lastNotice = useCommunityWorkspaceStore((s) => s.lastNotice);
  const connectionState = useCommunityWorkspaceStore((s) => s.connectionState);
  const sendBlockedByConn = connectionBlocksSend(connectionState);
  const accessRevoked = connectionState === "ACCESS_REVOKED";

  const [emojiOpen, setEmojiOpen] = useState(false);
  const [stickerOpen, setStickerOpen] = useState(false);
  const sendSticker = useCommunityWorkspaceStore((s) => s.sendSticker);
  const [mentionOpen, setMentionOpen] = useState(false);
  const [mentionIndex, setMentionIndex] = useState(0);
  const fileRef = useRef<HTMLInputElement>(null);
  const textRef = useRef<HTMLTextAreaElement>(null);
  // Handles the author picked from the mention list -> user ids, encoded as <@id> on send.
  const pickedRef = useRef(new Map<string, string>());

  const bundle = ensureBundle(communityId);
  const can = useMessagingCan();
  const channelOpen = channel.state !== "ARCHIVED" && channel.state !== "DELETED";
  const canSendBase = channelOpen && can(threadRootId ? "SEND_IN_THREADS" : "SEND_MESSAGES");
  const canSend = canSendBase && !accessRevoked;
  const isAnnounce = channel.channelType === "ANNOUNCEMENT";
  const canAttach = canSend && !sendBlockedByConn && can("ATTACH_FILES");
  const uploading = attachmentDrafts.some((d) => !d.error && d.progress < 100);
  const entitlement = bundle.entitlement;
  const maxChars = entitlement?.maxBodyChars ?? 4000;

  const editing = editTargetId
    ? bundle.messages.find((m) => m.id === editTargetId)
    : undefined;
  const replyTo =
    replyTargetId && !threadRootId
      ? bundle.messages.find((m) => m.id === replyTargetId)
      : undefined;

  function updateDraft(text: string) {
    if (threadRootId) setThreadDraft(threadRootId, text);
    else setDraft(channel.id, text);
    if (!threadRootId && text.trim()) notifyTyping(channel.id);
    const open = /(?:^|\s)@[\w]*$/.test(text);
    setMentionOpen(open);
    if (open) setMentionIndex(0);
  }

  // Grow with the content: one line when empty, up to ~40% of the viewport.
  useLayoutEffect(() => {
    const el = textRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, Math.round(window.innerHeight * 0.4))}px`;
  }, [draft]);

  function onSend() {
    if (editing) {
      const res = editMessage(
        communityId,
        editing.id,
        encodeMentions(draft, pickedRef.current),
        editing.version ?? 1,
      );
      if (res.ok) {
        updateDraft("");
        pickedRef.current.clear();
      }
      return;
    }
    if (!canSend || uploading || (!draft.trim() && attachmentDrafts.length === 0)) return;
    const res = sendMessage(communityId, channel.id, encodeMentions(draft, pickedRef.current), {
      replyToId: replyTargetId,
      threadRootId: threadRootId ?? null,
    });
    if (res.ok) pickedRef.current.clear();
    if (res.ok && threadRootId) setThreadDraft(threadRootId, "");
  }

  function pickMention(handle: string, userId: string | null) {
    if (userId) pickedRef.current.set(handle.toLowerCase(), userId);
    updateDraft(draft.replace(/@[\w]*$/, `@${handle} `));
    setMentionOpen(false);
    textRef.current?.focus();
  }

  function onKeyDown(e: React.KeyboardEvent<HTMLTextAreaElement>) {
    if (mentionOpen && mentionOptions.length > 0) {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        const d = e.key === "ArrowDown" ? 1 : -1;
        setMentionIndex((i) => (i + d + mentionOptions.length) % mentionOptions.length);
        return;
      }
      if (e.key === "Enter" || e.key === "Tab") {
        e.preventDefault();
        const o = mentionOptions[mentionIndex] ?? mentionOptions[0];
        pickMention(o.handle, o.userId);
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        setMentionOpen(false);
        return;
      }
    }
    if (e.key === "Escape" && (editing || replyTo)) {
      e.preventDefault();
      if (editing) {
        setEditTargetId(null);
        updateDraft("");
      }
      if (replyTo) setReplyTargetId(null);
      return;
    }
    // Up on an empty composer edits your latest message here, as in most chat apps.
    if (e.key === "ArrowUp" && !draft && !editing && !threadRootId) {
      const mine = [...bundle.messages]
        .reverse()
        .find((m) => m.channelId === channel.id && m.authorId === bundle.actorId && m.status !== "DELETED");
      if (mine) {
        e.preventDefault();
        setEditTargetId(mine.id);
        setDraft(channel.id, mine.body);
      }
      return;
    }
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      onSend();
    }
  }

  function onFiles(fileList: FileList | null) {
    if (!fileList || !canAttach) return;
    const files = Array.from(fileList);
    let count = attachmentDrafts.length;
    for (const file of files) {
      if (count >= MAX_FILES_PER_MESSAGE) {
        useCommunityWorkspaceStore.setState({ lastNotice: t("composer.tooMany", { count: MAX_FILES_PER_MESSAGE }) });
        break;
      }
      const type = file.type || "application/octet-stream";
      if (!attachmentTypeAllowed(type)) {
        useCommunityWorkspaceStore.setState({ lastNotice: t("composer.typeNotAllowed", { name: file.name }) });
        continue;
      }
      count++;
      const id = `att-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`;
      useCommunityWorkspaceStore.setState((s) => ({
        attachmentDrafts: {
          ...s.attachmentDrafts,
          [channel.id]: [
            ...(s.attachmentDrafts[channel.id] ?? []),
            { id, fileName: file.name, mime: type, sizeBytes: file.size, objectUrl: "", progress: 0, scanState: "PENDING" },
          ],
        },
      }));
      uploadAttachment(channel.id, file, (progress) => updateAttachmentDraft(channel.id, id, { progress }))
        .then((assetId) => updateAttachmentDraft(channel.id, id, { assetId, progress: 100 }))
        .catch((err: unknown) => {
          const quota = isMessagingLiveQuota(err);
          updateAttachmentDraft(channel.id, id, {
            progress: 100,
            error: quota ? quotaMessage(t, err) : t("composer.uploadFailed", { name: file.name }),
          });
        });
    }
  }

  const mentionQuery = (draft.match(/@([\w]*)$/)?.[1] ?? "").toLowerCase();
  const mentionOptions = (() => {
    const out: { handle: string; label: string; userId: string | null }[] = [];
    if (can("MENTION_EVERYONE") && "everyone".startsWith(mentionQuery)) {
      out.push({ handle: "everyone", label: "", userId: null });
    }
    for (const m of bundle.members) {
      if (out.length >= 8) break;
      if (m.id === bundle.actorId) continue;
      if (m.handle.toLowerCase().startsWith(mentionQuery) || m.displayName.toLowerCase().includes(mentionQuery)) {
        out.push({ handle: m.handle, label: m.displayName, userId: m.id });
      }
    }
    return out;
  })();

  return (
    <footer className="relative shrink-0 bg-glitch-bg px-3 pt-1 pb-3 sm:px-5">
      {accessRevoked ? (
        <p className="mb-2 rounded-lg border border-red-500/30 bg-red-500/10 px-3 py-2 text-xs text-red-100/90">
          {t("composer.accessLost")}
        </p>
      ) : null}
      <OfflineDraftNotice state={connectionState} />
      {isAnnounce && !canPublishAnnouncement(can) && !threadRootId ? (
        <p className="mb-2 text-xs text-glitch-muted">
          {t("composer.announceOnly")}
        </p>
      ) : null}
      {channel.slowmodeSeconds > 0 && canSend ? (
        <p className="mb-2 text-xs text-glitch-muted">
          {t("composer.slowmode", { seconds: channel.slowmodeSeconds })}
        </p>
      ) : null}

      {replyTo ? (
        <div className="mb-2 flex items-center gap-2 rounded-lg border border-glitch-border/60 bg-glitch-surface/30 px-3 py-2 text-xs">
          <span className="text-glitch-muted">{t("workspace.replyingTo")}</span>
          <span className="truncate text-glitch-text">{replyTo.body.slice(0, 80)}</span>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="ml-auto h-6 w-6 p-0"
            aria-label={t("workspace.cancelReply")}
            onClick={() => setReplyTargetId(null)}
          >
            <X className="size-3.5" />
          </Button>
        </div>
      ) : null}

      {editing ? (
        <div className="mb-2 flex items-center gap-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs">
          <span className="text-amber-700 dark:text-amber-100/90">{t("workspace.editingMessage")}</span>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="ml-auto h-6 w-6 p-0"
            aria-label={t("workspace.cancelEdit")}
            onClick={() => {
              setEditTargetId(null);
              updateDraft("");
            }}
          >
            <X className="size-3.5" />
          </Button>
        </div>
      ) : null}

      {!threadRootId ? (
        <TypingIndicator
          channelId={channel.id}
          selfId={bundle.actorId}
          nameOf={(id) => bundle.members.find((m) => m.id === id)?.displayName}
        />
      ) : null}
      {attachmentDrafts.length > 0 ? (
        <ul className="mb-2 flex flex-wrap gap-2">
          {attachmentDrafts.map((a) => (
            <li
              key={a.id}
              className="flex flex-col gap-1 rounded-lg border border-glitch-border/60 bg-glitch-surface/40 px-2 py-1.5 text-xs text-glitch-muted"
            >
              <div className="flex items-center gap-2">
                <span className="max-w-[10rem] truncate">{a.fileName}</span>
                <span className={cn("text-[10px]", a.error && "text-destructive")}>
                  {a.error
                    ? a.error
                    : a.progress < 100
                      ? `${a.progress}%`
                      : t("composer.ready")}
                </span>
                <button
                  type="button"
                  className="ml-auto text-glitch-muted hover:text-glitch-text"
                  aria-label={t("composer.removeFile", { name: a.fileName })}
                  onClick={() => removeAttachmentDraft(channel.id, a.id)}
                >
                  <X className="size-3" />
                </button>
              </div>
              {a.progress < 100 ? (
                <span
                  className="h-1 overflow-hidden rounded-full bg-glitch-border/60"
                  aria-hidden
                >
                  <span
                    className="block h-full bg-glitch-accent transition-[width]"
                    style={{ width: `${a.progress}%` }}
                  />
                </span>
              ) : null}
            </li>
          ))}
        </ul>
      ) : null}

      <div
        className={cn(
          "relative rounded-xl bg-glitch-surface/70 ring-1 ring-glitch-border/70 motion-safe:transition-shadow motion-safe:duration-200 focus-within:ring-glitch-accent/50",
          (!canSend || sendBlockedByConn) && "opacity-70",
        )}
        onDragOver={(e) => {
          if (!canAttach) return;
          e.preventDefault();
        }}
        onDrop={(e) => {
          if (!canAttach) return;
          e.preventDefault();
          onFiles(e.dataTransfer.files);
        }}
      >
        {mentionOpen && canSend && mentionOptions.length > 0 ? (
          <ul
            role="listbox"
            aria-label={t("composer.mentionList")}
            className="absolute inset-x-0 bottom-full mb-2 max-h-64 overflow-y-auto rounded-xl border border-glitch-border/70 bg-glitch-surface py-1 text-sm shadow-2xl"
          >
            {mentionOptions.map((o, i) => (
              <li key={o.handle} role="option" aria-selected={i === mentionIndex}>
                <button
                  type="button"
                  className={cn(
                    "flex w-full items-center gap-2 px-3 py-1.5 text-left",
                    i === mentionIndex ? "bg-glitch-accent/15 text-glitch-text" : "hover:bg-glitch-surface-2",
                  )}
                  onMouseEnter={() => setMentionIndex(i)}
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => pickMention(o.handle, o.userId)}
                >
                  <span className="font-medium">{o.label || `@${o.handle}`}</span>
                  {o.label ? <span className="truncate text-glitch-muted">@{o.handle}</span> : null}
                </button>
              </li>
            ))}
          </ul>
        ) : null}

        {emojiOpen ? (
          <div className="absolute right-0 bottom-full mb-2 grid grid-cols-6 gap-0.5 rounded-xl border border-glitch-border/70 bg-glitch-surface p-2 shadow-2xl">
            {REACTION_EMOJI_PICKER.map((em) => (
              <button
                key={em}
                type="button"
                className="rounded-md p-1.5 text-lg hover:bg-glitch-surface-2"
                onClick={() => {
                  updateDraft(draft + em);
                  setEmojiOpen(false);
                  textRef.current?.focus();
                }}
              >
                {em}
              </button>
            ))}
          </div>
        ) : null}

        <div className="flex items-end gap-1 p-1.5">
          <input
            ref={fileRef}
            type="file"
            multiple
            className="hidden"
            onChange={(e) => {
              onFiles(e.target.files);
              e.target.value = "";
            }}
          />
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="size-9 shrink-0 rounded-lg p-0 text-glitch-muted hover:text-glitch-text"
            disabled={!canAttach}
            aria-label={t("composer.attach")}
            title={canAttach ? t("composer.attach") : t("composer.attachDisabled")}
            onClick={() => fileRef.current?.click()}
          >
            <Paperclip className="size-[18px]" />
          </Button>
          <label className="sr-only" htmlFor={`composer-${draftKey}`}>
            {t("composer.draftLabel")}
          </label>
          <textarea
            ref={textRef}
            id={`composer-${draftKey}`}
            rows={1}
            disabled={(!canSend && !editing) || accessRevoked}
            value={draft}
            maxLength={maxChars}
            onChange={(e) => updateDraft(e.target.value)}
            onKeyDown={onKeyDown}
            placeholder={
              accessRevoked
                ? t("workspace.placeholderRevoked")
                : canSend || editing
                  ? threadRootId
                    ? t("workspace.placeholderThread")
                    : t("workspace.placeholderChannel", { name: channel.name })
                  : channel.state === "ARCHIVED"
                    ? t("workspace.placeholderArchived")
                    : t("workspace.placeholderNoSend")
            }
            className="max-h-[40vh] min-h-9 flex-1 resize-none bg-transparent px-1 py-[7px] text-[15px] leading-[1.45] text-glitch-text placeholder:text-glitch-muted focus:outline-none disabled:opacity-50"
          />
          {draft.length > maxChars * 0.8 ? (
            <span
              className={cn(
                "shrink-0 self-center px-1 text-[11px] tabular-nums",
                draft.length >= maxChars ? "text-glitch-danger" : "text-glitch-muted",
              )}
            >
              {maxChars - draft.length}
            </span>
          ) : null}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="size-9 shrink-0 rounded-lg p-0 text-glitch-muted hover:text-glitch-text"
            disabled={!canSend && !editing}
            aria-label={t("composer.emoji")}
            aria-expanded={emojiOpen}
            title={t("composer.emoji")}
            onClick={() => setEmojiOpen((o) => !o)}
          >
            <Smile className="size-[18px]" />
          </Button>
          <div className="relative">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="size-9 shrink-0 rounded-lg p-0 text-glitch-muted hover:text-glitch-text"
              disabled={!canSend || Boolean(editing) || sendBlockedByConn}
              aria-label={t("stickers.open")}
              aria-expanded={stickerOpen}
              title={t("stickers.open")}
              onClick={() => {
                setEmojiOpen(false);
                setStickerOpen((o) => !o);
              }}
            >
              <Sticker className="size-[18px]" />
            </Button>
            {stickerOpen ? (
              <StickerPicker
                onClose={() => {
                  setStickerOpen(false);
                  textRef.current?.focus();
                }}
                onPick={(s, pack) => {
                  const res = sendSticker(communityId, channel.id, toMessageSticker(s, pack?.name), {
                    threadRootId: threadRootId ?? null,
                  });
                  if (res.ok) setStickerOpen(false);
                }}
              />
            ) : null}
          </div>
          <Button
            type="button"
            size="sm"
            disabled={
              accessRevoked ||
              (!canSend && !editing) ||
              uploading ||
              (!draft.trim() && attachmentDrafts.length === 0)
            }
            className="size-9 shrink-0 rounded-lg bg-glitch-accent p-0 text-glitch-bg hover:bg-glitch-accent/90 disabled:bg-glitch-surface-2 disabled:text-glitch-muted"
            onClick={onSend}
            aria-label={editing ? t("composer.saveEdit") : t("composer.send")}
            title={uploading ? t("composer.waitUploads") : t("composer.sendHint")}
          >
            <SendHorizontal className="size-4" aria-hidden />
          </Button>
        </div>
      </div>
      {lastNotice ? (
        <p className="mt-1.5 text-[10px] text-glitch-muted" role="status">
          {lastNotice}
        </p>
      ) : null}
    </footer>
  );
}
