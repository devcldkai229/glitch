"use client";

import { useState } from "react";
import { Loader2, MessageCircle, Send, Trash2, X } from "lucide-react";
import { toast } from "sonner";

import { EmptyState, ErrorState, ListSkeleton } from "@/components/common/states";
import { UserAvatar } from "@/components/common/user-avatar";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Textarea } from "@/components/ui/textarea";
import { useAddComment, useComments, useDeleteComment } from "@/hooks/glints/use-glints";
import { useFormat, useT } from "@/i18n/provider";
import type { Glint, GlintComment } from "@/lib/glints/types";
import type { ProfileRef } from "@/lib/community/mappers";
import { cn } from "@/lib/utils";

function CommentRow({
  c,
  profiles,
  glint,
  onReply,
}: {
  c: GlintComment;
  profiles: Record<string, ProfileRef>;
  glint: Glint;
  onReply?: (c: GlintComment) => void;
}) {
  const t = useT();
  const fmt = useFormat();
  const del = useDeleteComment(glint.id);
  const [open, setOpen] = useState(false);
  const p = profiles[c.author_user_id];
  const name = c.mine ? t("glints.comments.you") : (p?.displayName ?? t("glints.card.unknownAuthor"));
  const visible = c.state === "VISIBLE";
  return (
    <li className="space-y-2">
      <div className="flex gap-2.5">
        <UserAvatar name={p?.displayName ?? name} dicebearSeed={p?.avatarSeed ?? null} size="sm" />
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2 text-xs">
            <span className="font-semibold text-glitch-text">{name}</span>
            <time dateTime={c.created_at} className="text-glitch-muted">
              {fmt.relative(c.created_at)}
            </time>
          </div>
          <p className={visible ? "whitespace-pre-wrap break-words text-sm text-glitch-text" : "text-sm italic text-glitch-muted"}>
            {visible ? c.body : t("glints.comments.deletedBody")}
          </p>
          <div className="flex items-center gap-1">
            {onReply && visible && glint.allow_comments ? (
              <Button variant="ghost" size="xs" onClick={() => onReply(c)}>
                {t("glints.comments.reply")}
              </Button>
            ) : null}
            {visible ? (
              <Button
                variant="ghost"
                size="icon-xs"
                aria-label={t("glints.comments.delete")}
                onClick={() =>
                  del.mutate(c.id, {
                    onSuccess: () => toast.success(t("glints.comments.deleted")),
                    onError: () => toast.error(t("glints.card.error")),
                  })
                }
                className={c.mine ? "" : "sr-only focus:not-sr-only"}
              >
                <Trash2 aria-hidden />
              </Button>
            ) : null}
            {!c.parent_id && c.reply_count > 0 ? (
              <Button variant="ghost" size="xs" onClick={() => setOpen((v) => !v)} aria-expanded={open}>
                {open ? t("glints.comments.hideReplies") : t("glints.comments.showReplies", { count: c.reply_count })}
              </Button>
            ) : null}
          </div>
        </div>
      </div>
      {open ? <Replies glint={glint} parent={c} /> : null}
    </li>
  );
}

function Replies({ glint, parent }: { glint: Glint; parent: GlintComment }) {
  const q = useComments(glint.id, parent.id);
  const items = q.data?.pages.flatMap((p) => p.items) ?? [];
  const profiles = Object.assign({}, ...(q.data?.pages.map((p) => p.profiles) ?? []));
  if (q.isLoading) return <Loader2 className="ml-10 size-4 motion-safe:animate-spin text-glitch-muted" aria-hidden />;
  return (
    <ul className="ml-10 space-y-3 border-l border-glitch-border/70 pl-3">
      {items.map((c) => (
        <CommentRow key={c.id} c={c} profiles={profiles} glint={glint} />
      ))}
    </ul>
  );
}

/** Comments of one Glint: the list and the composer (sheet or side panel). */
function CommentsBody({ glint }: { glint: Glint | null }) {
  const t = useT();
  const [body, setBody] = useState("");
  const [replyTo, setReplyTo] = useState<GlintComment | null>(null);
  const q = useComments(glint?.id ?? null);
  const add = useAddComment(glint?.id ?? "");
  const items = q.data?.pages.flatMap((p) => p.items) ?? [];
  const profiles: Record<string, ProfileRef> = Object.assign({}, ...(q.data?.pages.map((p) => p.profiles) ?? []));
  const send = () => {
    const text = body.trim();
    if (!text || !glint) return;
    add.mutate(
      { body: text, parentId: replyTo?.id },
      {
        onSuccess: () => {
          setBody("");
          setReplyTo(null);
        },
        onError: () => toast.error(t("glints.card.error")),
      },
    );
  };
  const replyName = replyTo ? (profiles[replyTo.author_user_id]?.displayName ?? t("glints.card.unknownAuthor")) : "";
  return (
    <>
        <div className="scroll-quiet min-h-0 flex-1 overflow-y-auto p-4">
          {q.isLoading ? (
            <ListSkeleton rows={4} />
          ) : q.isError ? (
            <ErrorState compact onRetry={() => void q.refetch()} />
          ) : items.length === 0 ? (
            <EmptyState compact icon={MessageCircle} title={t("glints.comments.empty")} description={t("glints.comments.emptyBody")} />
          ) : (
            <ul className="space-y-4">
              {items.map((c) => (
                <CommentRow key={c.id} c={c} profiles={profiles} glint={glint!} onReply={setReplyTo} />
              ))}
            </ul>
          )}
          {q.hasNextPage ? (
            <Button variant="outline" size="sm" className="mt-4 w-full" onClick={() => void q.fetchNextPage()} disabled={q.isFetchingNextPage}>
              {t("glints.loadMore")}
            </Button>
          ) : null}
        </div>
        <div className="border-t border-glitch-border/70 p-3">
          {glint && !glint.allow_comments ? (
            <p className="text-sm text-glitch-muted">{t("glints.comments.off")}</p>
          ) : (
            <form
              className="space-y-2"
              onSubmit={(e) => {
                e.preventDefault();
                send();
              }}
            >
              {replyTo ? (
                <div className="flex items-center justify-between text-xs text-glitch-muted">
                  <span>{t("glints.comments.replyPlaceholder", { name: replyName })}</span>
                  <Button type="button" variant="ghost" size="icon-xs" aria-label={t("glints.comments.cancelReply")} onClick={() => setReplyTo(null)}>
                    <X aria-hidden />
                  </Button>
                </div>
              ) : null}
              <div className="flex items-end gap-2">
                <Textarea
                  value={body}
                  maxLength={2000}
                  rows={2}
                  onChange={(e) => setBody(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" && !e.shiftKey) {
                      e.preventDefault();
                      send();
                    }
                  }}
                  aria-label={t("glints.comments.placeholder")}
                  placeholder={replyTo ? t("glints.comments.replyPlaceholder", { name: replyName }) : t("glints.comments.placeholder")}
                  className="min-h-0 flex-1 resize-none"
                />
                <Button type="submit" size="icon" disabled={!body.trim() || add.isPending} aria-label={t("glints.comments.send")}>
                  {add.isPending ? <Loader2 className="motion-safe:animate-spin" aria-hidden /> : <Send aria-hidden />}
                </Button>
              </div>
            </form>
          )}
        </div>
    </>
  );
}

export function CommentsSheet({ glint, onClose }: { glint: Glint | null; onClose: () => void }) {
  const t = useT();
  return (
    <Sheet open={Boolean(glint)} onOpenChange={(o) => !o && onClose()}>
      <SheetContent side="right" className="flex w-full flex-col gap-0 p-0 sm:max-w-md">
        <SheetHeader className="border-b border-glitch-border/70 p-4">
          <SheetTitle>{t("glints.comments.title")}</SheetTitle>
          <SheetDescription className="sr-only">{glint?.caption.slice(0, 80) ?? ""}</SheetDescription>
        </SheetHeader>
        <CommentsBody glint={glint} />
      </SheetContent>
    </Sheet>
  );
}

/** Comments docked beside the Flow (the video moves left to make room). */
export function CommentsPanel({ glint, onClose, className }: { glint: Glint | null; onClose: () => void; className?: string }) {
  const t = useT();
  return (
    <aside aria-labelledby="flow-comments" className={cn("flex min-h-0 flex-col border-l border-glitch-border/70 bg-glitch-surface", className)} data-testid="comments-panel">
      <div className="flex items-center justify-between gap-2 border-b border-glitch-border/70 px-4 py-3">
        <h2 id="flow-comments" className="font-semibold text-glitch-text">
          {t("glints.comments.title")}
          {glint ? <span className="ml-1.5 text-sm font-normal text-glitch-muted tabular-nums">{glint.comment_count}</span> : null}
        </h2>
        <Button variant="ghost" size="icon-sm" aria-label={t("glints.comments.close")} onClick={onClose}>
          <X aria-hidden />
        </Button>
      </div>
      <CommentsBody key={glint?.id ?? "none"} glint={glint} />
    </aside>
  );
}
