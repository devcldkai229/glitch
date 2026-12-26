"use client";

import { useState } from "react";
import {
  Copy,
  Flag,
  History,
  Link2,
  MessageSquare,
  MoreHorizontal,
  Pencil,
  Pin,
  Smile,
  Trash2,
} from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import type { SampleMessage } from "@/data/community/types";
import { REACTION_EMOJI_PICKER } from "@/lib/community/messaging-connection";
import {
} from "@/lib/community/permissions";
import { actorMemberId } from "@/lib/community/messaging-mutations";
import { cn } from "@/lib/utils";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { useShell } from "@/components/app-shell/shell-context";
import { useT } from "@/i18n/provider";
import { ReportMessageDialog } from "@/components/community/workspace/report-message-dialog";
import { MessageTranslateButtons } from "@/components/interpreter/message-translate";

export function MessageHoverActions({
  communityId,
  message,
  hasThread,
}: {
  communityId: string;
  message: SampleMessage;
  hasThread?: boolean;
}) {
  const t = useT();
  const toggle = useCommunityWorkspaceStore((s) => s.toggleReaction);
  const setThread = useCommunityWorkspaceStore((s) => s.setOpenThreadId);
  const openThreadOnMessage = useCommunityWorkspaceStore(
    (s) => s.openThreadOnMessage,
  );
  const setReplyTargetId = useCommunityWorkspaceStore((s) => s.setReplyTargetId);
  const setEditTargetId = useCommunityWorkspaceStore((s) => s.setEditTargetId);
  const setDraft = useCommunityWorkspaceStore((s) => s.setDraft);
  const deleteMessage = useCommunityWorkspaceStore((s) => s.deleteMessage);
  const pinMessage = useCommunityWorkspaceStore((s) => s.pinMessage);
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const setRevisionsMessageId = useCommunityWorkspaceStore(
    (s) => s.setRevisionsMessageId,
  );
  const { showNotice } = useShell();
  const [reporting, setReporting] = useState(false);

  const can = useMessagingCan();
  const canReact = can("ADD_REACTIONS");
  const canManage = can("MANAGE_MESSAGES");
  const bundle = ensureBundle(communityId);
  const isOwn = message.authorId === actorMemberId(bundle);
  const deleted = message.status === "DELETED";
  // Revisions load on demand (#8), so any edited message offers them.
  const hasRevisions = Boolean(message.editedAt) && !message.sendState;

  return (
    <div
      className={cn(
        "absolute -top-3 right-2 z-10 flex items-center gap-0.5 rounded-lg border border-glitch-border/80 bg-glitch-bg/95 p-0.5 opacity-0 shadow-lg backdrop-blur-md",
        "motion-safe:transition-opacity motion-safe:duration-200",
        "group-hover:opacity-100 group-focus-within:opacity-100",
        "max-sm:opacity-100",
      )}
    >
      {canReact && !deleted ? (
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="h-7 w-7 p-0 text-glitch-muted"
                aria-label={t("workspace.addReaction")}
              />
            }
          >
            <Smile className="size-3.5" />
          </DropdownMenuTrigger>
          <DropdownMenuContent
            align="end"
            className="grid w-[220px] grid-cols-6 gap-0.5 p-2"
          >
            {REACTION_EMOJI_PICKER.map((emoji) => (
              <button
                key={emoji}
                type="button"
                className="rounded-md p-1.5 text-base hover:bg-glitch-surface"
                aria-label={t("workspace.react", { emoji })}
                onClick={() => toggle(communityId, message.id, emoji)}
              >
                {emoji}
              </button>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      ) : null}
      {!deleted && !message.sendState && message.body ? (
        <MessageTranslateButtons
          channelId={message.channelId}
          messageId={message.id}
          body={message.body}
          editedAt={message.editedAt}
        />
      ) : null}
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="h-7 w-7 p-0 text-glitch-muted"
        aria-label={t("workspace.reply")}
        disabled={deleted}
        onClick={() => setReplyTargetId(message.id)}
      >
        <MessageSquare className="size-3.5" />
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="h-7 w-7 p-0 text-glitch-muted"
        aria-label={hasThread ? t("workspace.viewThread") : t("workspace.openThread")}
        disabled={deleted}
        onClick={() => {
          openThreadOnMessage(communityId, message.id);
          setThread(message.id);
        }}
      >
        <MessageSquare className="size-3.5 opacity-80" />
      </Button>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-7 w-7 p-0 text-glitch-muted"
              aria-label={t("workspace.moreActions")}
            />
          }
        >
          <MoreHorizontal className="size-3.5" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-44">
          <DropdownMenuItem
            onClick={() => {
              void navigator.clipboard.writeText(message.body);
              showNotice(t("workspace.copied"), t("workspace.textCopied"));
            }}
            disabled={deleted || !message.body}
          >
            <Copy className="mr-2 size-3.5" />
            {t("workspace.copyText")}
          </DropdownMenuItem>
          <DropdownMenuItem
            onClick={() => {
              const url = `${window.location.pathname}#msg-${message.id}`;
              void navigator.clipboard.writeText(url);
              showNotice(t("workspace.copied"), t("workspace.linkCopied"));
            }}
          >
            <Link2 className="mr-2 size-3.5" />
            {t("workspace.copyLink")}
          </DropdownMenuItem>
          {isOwn && !deleted ? (
            <DropdownMenuItem
              onClick={() => {
                setEditTargetId(message.id);
                setDraft(message.channelId, message.body);
              }}
            >
              <Pencil className="mr-2 size-3.5" />
              {t("workspace.edit")}
            </DropdownMenuItem>
          ) : null}
          {(isOwn || canManage) && !deleted ? (
            <DropdownMenuItem
              className="text-red-300"
              onClick={() => {
                if (
                  window.confirm(t("workspace.deleteConfirm"))
                ) {
                  deleteMessage(communityId, message.id);
                }
              }}
            >
              <Trash2 className="mr-2 size-3.5" />
              {t("workspace.delete")}
            </DropdownMenuItem>
          ) : null}
          {canManage ? (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem
                onClick={() =>
                  pinMessage(communityId, message.id, !message.pinned)
                }
                disabled={deleted}
              >
                <Pin className="mr-2 size-3.5" />
                {message.pinned ? t("workspace.unpin") : t("workspace.pin")}
              </DropdownMenuItem>
              <DropdownMenuItem
                onClick={() => setRevisionsMessageId(message.id)}
                disabled={!hasRevisions && !deleted}
                title={
                  hasRevisions || deleted
                    ? t("workspace.revisionsHint")
                    : t("workspace.noRevisions")
                }
              >
                <History className="mr-2 size-3.5" />
                {t("workspace.revisions")}
              </DropdownMenuItem>
            </>
          ) : null}
          {!isOwn && !deleted && !message.sendState ? (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem
                data-testid="message-report"
                className="text-rose-300 focus:text-rose-200"
                onClick={() => setReporting(true)}
              >
                <Flag className="mr-2 size-3.5" />
                {t("workspace.report")}
              </DropdownMenuItem>
            </>
          ) : null}
        </DropdownMenuContent>
      </DropdownMenu>
      {reporting ? (
        <ReportMessageDialog
          open={reporting}
          onOpenChange={setReporting}
          channelId={message.channelId}
          messageId={message.id}
          preview={message.body ?? null}
        />
      ) : null}
    </div>
  );
}
