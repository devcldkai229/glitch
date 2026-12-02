"use client";

import { useMemo } from "react";
import { Plus } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import type { SampleReaction, WorkspaceMember } from "@/data/community/types";
import { REACTION_EMOJI_PICKER } from "@/lib/community/messaging-connection";
import { actorMemberId } from "@/lib/community/messaging-mutations";
import { useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function MessageReactions({
  communityId,
  messageId,
  reactions,
}: {
  communityId: string;
  messageId: string;
  reactions: SampleReaction[];
}) {
  const t = useT();
  const toggle = useCommunityWorkspaceStore((s) => s.toggleReaction);
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const can = useMessagingCan();
  const allowed = can("ADD_REACTIONS");
  const loadReactors = useCommunityWorkspaceStore((s) => s.live?.loadReactors);
  const bundle = ensureBundle(communityId);
  const actorId = actorMemberId(bundle);

  // No reactions yet: render nothing (the hover toolbar adds the first one), so an
  // empty row never pushes conversations apart.
  if (reactions.length === 0) return null;

  return (
    <div className="mt-1.5 flex flex-wrap items-center gap-1">
      {reactions.map((r) => (
        <ReactionChip
          key={r.emoji}
          reaction={r}
          members={bundle.members}
          actorId={actorId}
          allowed={allowed}
          onOpen={() => loadReactors?.(communityId, messageId, r.emoji)}
          onToggle={() => toggle(communityId, messageId, r.emoji)}
        />
      ))}
      {allowed ? (
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="h-6 gap-0.5 rounded-full border border-dashed border-glitch-border/70 px-1.5 text-[11px] text-glitch-muted opacity-0 motion-safe:transition-opacity group-hover:opacity-100 group-focus-within:opacity-100 max-sm:opacity-100"
                aria-label={t("workspace.addReaction")}
              />
            }
          >
            <Plus className="size-3" />
          </DropdownMenuTrigger>
          <DropdownMenuContent
            align="start"
            className="grid w-[220px] grid-cols-6 gap-0.5 p-2"
          >
            {REACTION_EMOJI_PICKER.map((emoji) => (
              <button
                key={emoji}
                type="button"
                className="rounded-md p-1.5 text-base hover:bg-glitch-surface"
                aria-label={`React ${emoji}`}
                onClick={() => toggle(communityId, messageId, emoji)}
              >
                {emoji}
              </button>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      ) : null}
    </div>
  );
}

function ReactionChip({
  reaction,
  members,
  actorId,
  allowed,
  onOpen,
  onToggle,
}: {
  reaction: SampleReaction;
  members: WorkspaceMember[];
  actorId: string;
  allowed: boolean;
  onOpen: () => void;
  onToggle: () => void;
}) {
  const t = useT();
  const reactors = useMemo(() => resolveReactors(reaction, members), [reaction, members]);

  return (
    <DropdownMenu onOpenChange={(open) => open && onOpen()}>
      <DropdownMenuTrigger
        render={
          <button
            type="button"
            className={cn(
              "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs motion-safe:transition motion-safe:duration-150",
              reaction.me
                ? "border-glitch-accent/50 bg-glitch-accent/15 text-glitch-text"
                : "border-glitch-border/70 bg-glitch-surface/40 text-glitch-muted hover:border-glitch-accent/30 hover:text-glitch-text",
              "motion-safe:active:scale-95",
            )}
            aria-label={t("workspace.reactors", { emoji: reaction.emoji, count: reaction.count })}
          />
        }
      >
        <span aria-hidden>{reaction.emoji}</span>
        <span className="tabular-nums">{reaction.count}</span>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="min-w-48 p-1.5">
        <p className="px-2 py-1 text-[10px] font-medium uppercase tracking-wide text-glitch-muted">
          {t("workspace.reactedWith", { emoji: reaction.emoji })}
        </p>
        {!reaction.reactorIds ? (
          <p className="px-2 py-1.5 text-xs text-glitch-muted" role="status">
            {t("common.loading")}
          </p>
        ) : null}
        {reactors.map((m) => (
          <div
            key={m.id}
            className="flex items-center gap-2 rounded-md px-2 py-1.5"
          >
            <span className="flex size-6 items-center justify-center rounded-full bg-glitch-surface text-[10px] font-semibold">
              {m.lettermark}
            </span>
            <span className="truncate text-xs text-glitch-text">
              {m.displayName || t("workspace.unknownMember")}
              {m.id === actorId ? (
                <span className="text-glitch-muted"> {t("workspace.you")}</span>
              ) : null}
            </span>
          </div>
        ))}
        <DropdownMenuSeparator />
        <DropdownMenuItem
          disabled={!allowed}
          onClick={onToggle}
          className="text-xs"
        >
          {reaction.me ? t("workspace.removeReaction") : t("workspace.addReaction2")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/** Reactors come from #11 when the menu opens; none are invented. */
function resolveReactors(reaction: SampleReaction, members: WorkspaceMember[]): WorkspaceMember[] {
  return (reaction.reactorIds ?? [])
    .map(
      (id) =>
        members.find((m) => m.id === id) ??
        // A reactor without a resolved profile still shows up.
        { id, communityId: "", displayName: "", handle: "", roleLabel: "", lettermark: "?" },
    )
    .slice(0, reaction.count);
}
