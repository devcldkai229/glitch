"use client";

import { Pin, X } from "lucide-react";

import { Button } from "@/components/ui/button";
import type {
  ChannelNode,
  CommunityWorkspaceBundle,
  SampleMessage,
} from "@/data/community/types";
import { formatMessageTime } from "@/lib/community/message-layout";
import { hasCapability } from "@/lib/community/permissions";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function CommunityContextPanel({
  bundle,
  channel,
  pinned,
}: {
  bundle: CommunityWorkspaceBundle;
  channel: ChannelNode;
  pinned: SampleMessage[];
}) {
  const mode = useCommunityWorkspaceStore((s) => s.contextPanel);
  const setMode = useCommunityWorkspaceStore((s) => s.setContextPanel);
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const pinMessage = useCommunityWorkspaceStore((s) => s.pinMessage);
  const jumpToMessage = useCommunityWorkspaceStore((s) => s.jumpToMessage);
  const canManage = hasCapability(persona, "MANAGE_MESSAGES");

  if (!mode) return null;

  return (
    <aside className="hidden w-[280px] shrink-0 flex-col border-l border-glitch-border/80 bg-glitch-bg xl:flex">
      <div className="flex items-center justify-between border-b border-glitch-border/70 px-3 py-3">
        <h2 className="font-display text-sm font-semibold text-glitch-text">
          {mode === "members"
            ? "Members"
            : mode === "pins"
              ? "Pinned"
              : "Channel"}
        </h2>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-8 w-8 p-0"
          aria-label="Close panel"
          onClick={() => setMode(null)}
        >
          <X className="size-4" />
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-3 py-3 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
        {mode === "members" ? (
          <ul className="space-y-2">
            {bundle.members.map((m) => (
              <li key={m.id} className="flex items-center gap-2.5">
                <span className="relative flex size-8 items-center justify-center rounded-full bg-glitch-surface text-xs font-semibold text-glitch-text">
                  {m.lettermark}
                  <span
                    className="absolute bottom-0 right-0 size-2 rounded-full bg-emerald-400 ring-2 ring-glitch-bg"
                    title="Sample presence"
                  />
                </span>
                <div className="min-w-0">
                  <p className="truncate text-sm text-glitch-text">
                    {m.displayName}
                  </p>
                  <p className="truncate text-[11px] text-glitch-muted">
                    {m.roleLabel} · @{m.handle}
                  </p>
                </div>
              </li>
            ))}
            <p className="pt-2 text-[10px] text-glitch-muted">
              Presence is sample data only.
            </p>
          </ul>
        ) : null}

        {mode === "pins" ? (
          <ul className="space-y-3">
            {pinned.length === 0 ? (
              <li className="text-sm text-glitch-muted">No pinned messages.</li>
            ) : (
              pinned.map((p) => (
                <li
                  key={p.id}
                  className="rounded-xl border border-glitch-border/60 bg-glitch-surface/30 p-3"
                >
                  <div className="flex items-center gap-1.5 text-[11px] text-glitch-accent">
                    <Pin className="size-3" aria-hidden />
                    {formatMessageTime(p.createdAt)}
                  </div>
                  <p className="mt-1 line-clamp-4 text-sm text-glitch-text/90">
                    {p.blocks?.find((b) => b.type === "heading")?.text ??
                      p.body}
                  </p>
                  <div className="mt-2 flex flex-wrap gap-1">
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      className="h-7 text-[10px]"
                      onClick={() => jumpToMessage(p.id)}
                    >
                      Jump
                    </Button>
                    {canManage ? (
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        className="h-7 text-[10px] text-glitch-muted"
                        onClick={() =>
                          pinMessage(bundle.communityId, p.id, false)
                        }
                      >
                        Unpin
                      </Button>
                    ) : null}
                  </div>
                </li>
              ))
            )}
          </ul>
        ) : null}

        {mode === "channel" ? (
          <dl className="space-y-3 text-sm">
            <div>
              <dt className="text-[11px] uppercase text-glitch-muted">Name</dt>
              <dd className="text-glitch-text">#{channel.name}</dd>
            </div>
            <div>
              <dt className="text-[11px] uppercase text-glitch-muted">Topic</dt>
              <dd className="text-glitch-text">
                {channel.topic || "No topic set"}
              </dd>
            </div>
            <div>
              <dt className="text-[11px] uppercase text-glitch-muted">Type</dt>
              <dd className="text-glitch-text">{channel.channelType}</dd>
            </div>
            {channel.slowmodeSeconds > 0 ? (
              <div>
                <dt className="text-[11px] uppercase text-glitch-muted">
                  Slowmode
                </dt>
                <dd className="text-glitch-text">
                  {channel.slowmodeSeconds}s (preview hint only)
                </dd>
              </div>
            ) : null}
            <p className="text-[10px] text-glitch-muted">
              Open threads from a message’s “View thread” control. Server thread
              search is not wired in this local preview.
            </p>
          </dl>
        ) : null}
      </div>
    </aside>
  );
}
