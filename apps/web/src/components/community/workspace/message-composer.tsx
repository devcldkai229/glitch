"use client";

import { useRef, useState } from "react";
import { Paperclip, SendHorizontal, Smile, X } from "lucide-react";

import { AttachmentQuotaHint } from "@/components/subscription/entitlement-hint";
import { Button } from "@/components/ui/button";
import type {
  AttachmentDraft,
  ChannelNode,
  WorkspacePersonaKind,
} from "@/data/community/types";
import { OfflineDraftNotice } from "@/components/realtime/offline-draft-notice";
import {
  connectionBlocksSend,
  REACTION_EMOJI_PICKER,
} from "@/lib/community/messaging-connection";
import {
  canAttachFiles,
  canPublishAnnouncement,
  canSendInChannel,
  hasCapability,
} from "@/lib/community/permissions";
import { TypingIndicator } from "@/components/community/workspace/typing-indicator";
import { useT } from "@/i18n/provider";
import { useTypingNotifier } from "@/providers/realtime-provider";
import { cn } from "@/lib/utils";
import { isMessagingLiveQuota, quotaMessage } from "@/lib/messaging/quota";
import { attachmentTypeAllowed, MAX_FILES_PER_MESSAGE, uploadAttachment } from "@/lib/messaging/upload";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { isMessagingLive } from "@/lib/messaging/messaging-data-source";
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
  const persona = useCommunityWorkspaceStore((s) => s.persona);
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
  const addAttachmentDraft = useCommunityWorkspaceStore((s) => s.addAttachmentDraft);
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
  const [mentionOpen, setMentionOpen] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);

  const bundle = ensureBundle(communityId);
  const can = useMessagingCan();
  const messagingLive = isMessagingLive();
  const channelOpen = channel.state !== "ARCHIVED" && channel.state !== "DELETED";
  const canSendBase = messagingLive
    ? channelOpen && can(threadRootId ? "SEND_IN_THREADS" : "SEND_MESSAGES")
    : threadRootId
      ? hasCapability(persona, "SEND_IN_THREADS") && channel.state !== "ARCHIVED"
      : canSendInChannel(persona, channel);
  const canSend = canSendBase && !accessRevoked;
  const isAnnounce = channel.channelType === "ANNOUNCEMENT";
  const canAttach = messagingLive
    ? canSend && !sendBlockedByConn && can("ATTACH_FILES")
    : canAttachFiles(persona) && canSend && !sendBlockedByConn;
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
    if (messagingLive && !threadRootId && text.trim()) notifyTyping(channel.id);
    setMentionOpen(text.endsWith("@") || /(?:^|\s)@[\w]*$/.test(text));
  }

  function onSend() {
    if (editing) {
      const res = editMessage(
        communityId,
        editing.id,
        draft,
        editing.version ?? 1,
      );
      if (res.ok) updateDraft("");
      return;
    }
    if (!canSend || uploading || (!draft.trim() && attachmentDrafts.length === 0)) return;
    const res = sendMessage(communityId, channel.id, draft, {
      replyToId: replyTargetId,
      threadRootId: threadRootId ?? null,
    });
    if (res.ok && threadRootId) setThreadDraft(threadRootId, "");
  }

  function onKeyDown(e: React.KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      onSend();
    }
  }

  function onLiveFiles(files: File[]) {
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

  function onFiles(files: FileList | null) {
    if (!files || !canAttach) return;
    if (messagingLive) {
      onLiveFiles(Array.from(files));
      return;
    }
    for (const file of Array.from(files)) {
      const objectUrl = URL.createObjectURL(file);
      const id = `att-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`;
      const draftAtt: AttachmentDraft = {
        id,
        fileName: file.name,
        mime: file.type || "application/octet-stream",
        sizeBytes: file.size,
        objectUrl,
        progress: 0,
        scanState: "PENDING",
      };
      const res = addAttachmentDraft(communityId, channel.id, draftAtt);
      if (!res.ok) {
        URL.revokeObjectURL(objectUrl);
        continue;
      }
      // Simulated upload + scan — user-triggered, labeled in tray.
      window.setTimeout(() => {
        useCommunityWorkspaceStore.setState((s) => {
          const list = s.attachmentDrafts[channel.id] ?? [];
          return {
            attachmentDrafts: {
              ...s.attachmentDrafts,
              [channel.id]: list.map((d) =>
                d.id === id ? { ...d, progress: 55 } : d,
              ),
            },
          };
        });
      }, 280);
      window.setTimeout(() => {
        useCommunityWorkspaceStore.setState((s) => {
          const list = s.attachmentDrafts[channel.id] ?? [];
          return {
            attachmentDrafts: {
              ...s.attachmentDrafts,
              [channel.id]: list.map((d) =>
                d.id === id
                  ? { ...d, progress: 100, scanState: "CLEAN" as const }
                  : d,
              ),
            },
          };
        });
      }, 700);
    }
  }

  function markDraftQuarantine(draftId: string) {
    useCommunityWorkspaceStore.setState((s) => {
      const list = s.attachmentDrafts[channel.id] ?? [];
      return {
        attachmentDrafts: {
          ...s.attachmentDrafts,
          [channel.id]: list.map((d) =>
            d.id === draftId
              ? { ...d, scanState: "QUARANTINED" as const, progress: 100 }
              : d,
          ),
        },
        lastNotice: "Attachment marked QUARANTINED (SIMULATED scan).",
      };
    });
  }

  const members = bundle.members.slice(0, 8);

  return (
    <footer className="shrink-0 border-t border-glitch-border/70 bg-glitch-bg/90 px-3 py-3 backdrop-blur-md sm:px-5">
      {accessRevoked ? (
        <p className="mb-2 rounded-lg border border-red-500/30 bg-red-500/10 px-3 py-2 text-xs text-red-100/90">
          You no longer have access — composer disabled. Drafts are kept.
        </p>
      ) : null}
      <OfflineDraftNotice state={connectionState} />
      {isAnnounce && !canPublishAnnouncement(persona) && !threadRootId ? (
        <p className="mb-2 text-xs text-glitch-muted">
          Announcement publishing requires MANAGE_MESSAGES.
        </p>
      ) : null}
      {channel.slowmodeSeconds > 0 && canSend ? (
        <p className="mb-2 text-xs text-glitch-muted">
          Slowmode preview: {channel.slowmodeSeconds}s between sends (not
          enforced remotely).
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

      {messagingLive && !threadRootId ? (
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
                      : messagingLive
                        ? t("composer.ready")
                        : a.scanState === "QUARANTINED"
                          ? "SIMULATED · quarantine"
                          : a.scanState}
                </span>
                {!messagingLive && a.progress >= 100 && a.scanState === "CLEAN" ? (
                  <button
                    type="button"
                    className="text-[10px] text-amber-200/90 underline"
                    onClick={() => markDraftQuarantine(a.id)}
                  >
                    Simulate quarantine
                  </button>
                ) : null}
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
          "rounded-2xl border border-glitch-border/80 bg-glitch-surface/35 motion-safe:transition-colors motion-safe:duration-200 focus-within:border-glitch-accent/40",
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
        <label className="sr-only" htmlFor={`composer-${draftKey}`}>
          Message draft
        </label>
        <textarea
          id={`composer-${draftKey}`}
          rows={2}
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
          className="min-h-[2.75rem] w-full resize-none bg-transparent px-3.5 pt-3 text-[15px] text-glitch-text placeholder:text-glitch-muted focus:outline-none disabled:opacity-50"
        />

        {mentionOpen && canSend ? (
          <ul className="mx-2 mb-1 max-h-36 overflow-y-auto rounded-lg border border-glitch-border/60 bg-glitch-bg py-1 text-sm">
            {canMentionEveryone(persona) ? (
              <li>
                <button
                  type="button"
                  className="w-full px-3 py-1.5 text-left hover:bg-glitch-surface/50"
                  onClick={() => {
                    updateDraft(draft.replace(/@[\w]*$/, "@everyone "));
                    setMentionOpen(false);
                  }}
                >
                  @everyone
                </button>
              </li>
            ) : null}
            {members.map((m) => (
              <li key={m.id}>
                <button
                  type="button"
                  className="w-full px-3 py-1.5 text-left hover:bg-glitch-surface/50"
                  onClick={() => {
                    updateDraft(
                      draft.replace(/@[\w]*$/, `@${m.handle} `),
                    );
                    setMentionOpen(false);
                  }}
                >
                  @{m.handle}{" "}
                  <span className="text-glitch-muted">{m.displayName}</span>
                </button>
              </li>
            ))}
          </ul>
        ) : null}

        {emojiOpen ? (
          <div className="mx-2 mb-1 grid grid-cols-6 gap-0.5 rounded-lg border border-glitch-border/60 bg-glitch-bg p-2">
            {REACTION_EMOJI_PICKER.map((em) => (
              <button
                key={em}
                type="button"
                className="rounded-md p-1.5 text-lg hover:bg-glitch-surface/50"
                onClick={() => {
                  updateDraft(draft + em);
                  setEmojiOpen(false);
                }}
              >
                {em}
              </button>
            ))}
          </div>
        ) : null}

        <div className="flex items-center gap-1 px-2 pb-2">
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
            className="h-8 w-8 p-0 text-glitch-muted"
            disabled={!canAttach}
            aria-label={t("composer.attach")}
            title={canAttach ? t("composer.attach") : t("composer.attachDisabled")}
            onClick={() => fileRef.current?.click()}
          >
            <Paperclip className="size-4" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-8 w-8 p-0 text-glitch-muted"
            disabled={!canSend && !editing}
            aria-label={t("composer.emoji")}
            title={t("composer.emoji")}
            onClick={() => setEmojiOpen((o) => !o)}
          >
            <Smile className="size-4" />
          </Button>
          <span className="ml-auto mr-2 hidden text-[10px] text-glitch-muted sm:inline" title={t("composer.sendHint")}>
            {draft.length}/{maxChars}
            {messagingLive ? null : " · Local preview"}
          </span>
          <Button
            type="button"
            size="sm"
            disabled={
              accessRevoked ||
              (!canSend && !editing) ||
              uploading ||
              (!draft.trim() && attachmentDrafts.length === 0)
            }
            className="h-8 gap-1 bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90"
            onClick={onSend}
            title={uploading ? t("composer.waitUploads") : messagingLive ? t("composer.sendHint") : t("composer.sendHint")}
          >
            <SendHorizontal className="size-3.5" aria-hidden />
            {editing ? t("composer.saveEdit") : t("composer.send")}
          </Button>
        </div>
      </div>
      {lastNotice ? (
        <p className="mt-1.5 text-[10px] text-glitch-muted" role="status">
          {lastNotice}
        </p>
      ) : null}
      {canAttach && !messagingLive ? <AttachmentQuotaHint communityId={communityId} /> : null}
    </footer>
  );
}

function canMentionEveryone(persona: WorkspacePersonaKind) {
  return hasCapability(persona, "MENTION_EVERYONE");
}
