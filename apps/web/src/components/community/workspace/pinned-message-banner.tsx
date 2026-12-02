"use client";

import { Pin } from "lucide-react";

import type { SampleMessage, WorkspaceMember } from "@/data/community/types";
import { formatMessageTime } from "@/lib/community/message-layout";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { useT } from "@/i18n/provider";

export function PinnedMessageBanner({
  pinned,
  communityId,
  members,
}: {
  pinned: SampleMessage[];
  communityId?: string;
  members: WorkspaceMember[];
}) {
  const t = useT();
  const setContextPanel = useCommunityWorkspaceStore((s) => s.setContextPanel);
  const revealMessage = useCommunityWorkspaceStore((s) => s.revealMessage);

  if (pinned.length === 0) return null;
  const first = pinned[0]!;
  const author = members.find((m) => m.id === first.authorId);
  const preview =
    first.blocks?.find((b) => b.type === "heading")?.text ??
    first.body.slice(0, 80);
  const thumb = first.attachments?.find((a) => a.kind === "image");

  return (
    <button
      type="button"
      className="flex w-full shrink-0 items-center gap-2.5 border-b border-glitch-border/60 bg-glitch-surface/25 px-4 py-2 text-left motion-safe:transition-colors hover:bg-glitch-surface/40"
      onClick={() => {
        setContextPanel("pins");
        if (communityId) void revealMessage(communityId, first.channelId, first.id, first.seq);
      }}
    >
      <Pin className="size-3.5 shrink-0 text-glitch-accent" aria-hidden />
      {thumb && thumb.kind === "image" ? (
        // eslint-disable-next-line @next/next/no-img-element -- signed attachment URL
        <img
          src={thumb.src}
          alt=""
          className="size-8 shrink-0 rounded object-cover ring-1 ring-glitch-border/60"
        />
      ) : null}
      <span className="min-w-0 flex-1 truncate text-xs text-glitch-muted">
        <span className="font-medium text-glitch-text">
          {author?.displayName ?? t("workspace.pinned")}
        </span>
        <span className="text-glitch-muted">
          {" "}
          · {formatMessageTime(first.createdAt)}
        </span>
        {" — "}
        {preview}
        {pinned.length > 1 ? ` · +${pinned.length - 1} more` : ""}
      </span>
      <span className="shrink-0 text-[10px] text-glitch-accent">{t("workspace.viewPins")}</span>
    </button>
  );
}
