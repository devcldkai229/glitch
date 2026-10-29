"use client";

import { X } from "lucide-react";
import { useEffect, useState } from "react";

import { MessageReactions } from "@/components/community/workspace/message-reactions";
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
} from "@/data/community/workspace-fixtures";
import { formatMessageTime } from "@/lib/community/message-layout";
import { canSendInThreads } from "@/lib/community/permissions";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function ThreadPanel({
  bundle,
  parent,
}: {
  bundle: CommunityWorkspaceBundle;
  parent: SampleMessage;
}) {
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
            <SheetTitle>Thread</SheetTitle>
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
          Thread
        </h2>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-8 w-8 p-0"
          aria-label="Close thread"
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
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const draft = useCommunityWorkspaceStore(
    (s) => s.threadDrafts[parent.id] ?? "",
  );
  const setDraft = useCommunityWorkspaceStore((s) => s.setThreadDraft);
  const replies = threadRepliesFor(bundle, parent.id);
  const author = memberById(bundle, parent.authorId);
  const canReply = canSendInThreads(persona);

  return (
    <div className="flex min-h-0 flex-1 flex-col">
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
          <p className="mt-1 whitespace-pre-wrap text-sm leading-relaxed text-glitch-text/90">
            {parent.body}
          </p>
          <MessageReactions
            communityId={bundle.communityId}
            messageId={parent.id}
            reactions={parent.reactions}
          />
        </div>

        <p className="text-[11px] font-medium uppercase tracking-wide text-glitch-muted">
          {replies.length} {replies.length === 1 ? "reply" : "replies"}
        </p>

        {replies.map((r) => {
          const a = memberById(bundle, r.authorId);
          return (
            <div key={r.id} className="flex gap-2.5">
              <span className="flex size-8 shrink-0 items-center justify-center rounded-full bg-glitch-surface text-[10px] font-semibold text-glitch-text">
                {a?.lettermark ?? "?"}
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex items-baseline gap-2">
                  <span className="text-sm font-medium text-glitch-text">
                    {a?.displayName}
                  </span>
                  <time className="text-[11px] text-glitch-muted">
                    {formatMessageTime(r.createdAt)}
                  </time>
                </div>
                <p className="mt-0.5 text-sm leading-relaxed text-glitch-text/90">
                  {r.body}
                </p>
                {r.reactions.length > 0 ? (
                  <div className="mt-1 flex gap-1">
                    {r.reactions.map((rx) => (
                      <span
                        key={rx.emoji}
                        className="rounded-full border border-glitch-border/60 px-1.5 py-0.5 text-[11px] text-glitch-muted"
                      >
                        {rx.emoji} {rx.count}
                      </span>
                    ))}
                  </div>
                ) : null}
              </div>
            </div>
          );
        })}
      </div>

      <div className="border-t border-glitch-border/70 p-3">
        <textarea
          rows={2}
          disabled={!canReply}
          value={draft}
          onChange={(e) => setDraft(parent.id, e.target.value)}
          placeholder={
            canReply ? "Reply in thread (draft only)" : "Cannot reply"
          }
          className={cn(
            "w-full resize-none rounded-xl border border-glitch-border bg-glitch-surface/40 px-3 py-2 text-sm text-glitch-text placeholder:text-glitch-muted disabled:opacity-50",
          )}
        />
        <p className="mt-1 text-[10px] text-glitch-muted">Draft only — not published.</p>
      </div>
    </div>
  );
}
