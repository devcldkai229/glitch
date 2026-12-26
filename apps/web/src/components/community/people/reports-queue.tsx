"use client";

import { useState } from "react";
import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { Bot, CheckCircle2, EyeOff, Flag, Hash, Loader2, ShieldCheck, Trash2 } from "lucide-react";

import { EmptyState, ErrorState } from "@/components/common/states";
import { UserAvatar } from "@/components/common/user-avatar";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useShell } from "@/components/app-shell/shell-context";
import type { CommunityWorld } from "@/data/community/types";
import { useFormat, useT } from "@/i18n/provider";
import { messagingApi, type ReportQueueItemWire, type ReportState } from "@/lib/messaging/live-client";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

const TABS: ReportState[] = ["OPEN", "ACTIONED", "DISMISSED"];

const reportKeys = {
  queue: (communityId: string, state: ReportState) => ["messaging", "reports", communityId, state] as const,
};

/**
 * Reported messages of the channels the caller moderates (GL-ADR-056).
 * Messaging filters by Community's MANAGE_MESSAGES on each channel, so a
 * member who moderates nothing simply sees an empty queue. Reporters are
 * never shown.
 */
export function ReportsQueue({ community }: { community: CommunityWorld }) {
  const t = useT();
  const fmt = useFormat();
  const qc = useQueryClient();
  const { showNotice } = useShell();
  const [state, setState] = useState<ReportState>("OPEN");
  const [busy, setBusy] = useState<string | null>(null);
  const [status, setStatus] = useState<string | null>(null);
  // Deleting is for everyone: the first click arms the button, the second deletes.
  const [armed, setArmed] = useState<string | null>(null);
  const channels = useCommunityWorkspaceStore((s) => s.getBundle(community.id)?.channels);
  const channelName = (id: string) => channels?.find((c) => c.id === id)?.name;

  const q = useInfiniteQuery({
    queryKey: reportKeys.queue(community.id, state),
    queryFn: ({ pageParam }) => messagingApi.reportQueue(community.id, state, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
    refetchInterval: state === "OPEN" ? 30_000 : false,
  });
  const items = q.data?.pages.flatMap((p) => p.items) ?? [];
  const profiles = Object.assign({}, ...(q.data?.pages.map((p) => p.profiles ?? {}) ?? []));

  async function decide(item: ReportQueueItemWire, action: "DISMISS" | "DELETE_MESSAGE") {
    if (action === "DELETE_MESSAGE" && armed !== item.id) {
      setArmed(item.id);
      return;
    }
    setArmed(null);
    setBusy(item.id);
    try {
      const r = await messagingApi.resolveReport(item.id, action);
      // Inline, not a modal: a moderator works through many reports in a row.
      setStatus(t("moderation.reports.done", { n: r.closed }));
      void qc.invalidateQueries({ queryKey: ["messaging", "reports", community.id] });
    } catch {
      showNotice(t("moderation.reports.title"), t("moderation.reports.failed"));
    } finally {
      setBusy(null);
    }
  }

  return (
    <section className="rounded-2xl border border-glitch-border bg-glitch-surface/40 p-4 sm:p-5" data-testid="reports-queue">
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="flex items-center gap-2 font-display text-lg font-semibold">
            <Flag className="size-4 text-rose-400" aria-hidden />
            {t("moderation.reports.title")}
          </h2>
          <p className="mt-1 max-w-xl text-sm text-glitch-muted">{t("moderation.reports.subtitle")}</p>
        </div>
        <div role="tablist" className="flex rounded-lg border border-glitch-border bg-glitch-bg/60 p-0.5 text-sm">
          {TABS.map((s) => (
            <button
              key={s}
              type="button"
              role="tab"
              aria-selected={state === s}
              data-testid={`reports-tab-${s}`}
              onClick={() => {
                setState(s);
                setStatus(null);
              }}
              className={cn(
                "rounded-md px-3 py-1.5 transition-colors",
                state === s ? "bg-glitch-surface text-glitch-text shadow-sm" : "text-glitch-muted hover:text-glitch-text",
              )}
            >
              {t(`moderation.reports.${s === "OPEN" ? "open" : s === "ACTIONED" ? "actioned" : "dismissed"}`)}
            </button>
          ))}
        </div>
      </header>

      <p role="status" aria-live="polite" className="mt-2 min-h-5 text-sm text-emerald-300" data-testid="reports-status">
        {status}
      </p>
      <div className="mt-2 space-y-3">
        {q.isPending ? (
          Array.from({ length: 2 }, (_, i) => <Skeleton key={i} className="h-28 w-full rounded-xl" />)
        ) : q.isError ? (
          <ErrorState compact onRetry={() => void q.refetch()} />
        ) : items.length === 0 ? (
          <EmptyState
            compact
            icon={ShieldCheck}
            title={state === "OPEN" ? t("moderation.reports.empty") : t("moderation.reports.emptyClosed")}
          />
        ) : (
          items.map((it) => {
            const m = it.message;
            const author = m?.author_id ? profiles[m.author_id] : undefined;
            const name = channelName(it.channel_id);
            const hidden = m?.moderation_state === "RESTRICTED" && !m.deleted;
            const byMembers = it.reports - (it.ai ? 1 : 0);
            return (
              <article
                key={it.id}
                data-testid="report-item"
                className="rounded-xl border border-glitch-border bg-glitch-bg/50 p-3.5"
              >
                <div className="flex flex-wrap items-center gap-2 text-xs">
                  {it.ai ? (
                    <span
                      className="inline-flex items-center gap-1 rounded-full bg-glitch-accent/15 px-2 py-0.5 font-semibold text-glitch-accent"
                      data-testid="report-ai"
                    >
                      <Bot className="size-3" aria-hidden />
                      {it.ai.confidence === null
                        ? t("moderation.reports.ai", { category: t(`moderation.category.${it.ai.category}`) })
                        : t("moderation.reports.aiScore", {
                            category: t(`moderation.category.${it.ai.category}`),
                            score: Math.round(it.ai.confidence * 100),
                          })}
                    </span>
                  ) : null}
                  {hidden ? (
                    <span className="inline-flex items-center gap-1 rounded-full bg-amber-400/15 px-2 py-0.5 font-semibold text-amber-200">
                      <EyeOff className="size-3" aria-hidden />
                      {t("moderation.reports.hidden")}
                    </span>
                  ) : null}
                  {byMembers > 0 ? (
                    <span className="rounded-full bg-rose-500/15 px-2 py-0.5 font-semibold text-rose-300">
                      {byMembers === 1 ? t("moderation.reports.countOne") : t("moderation.reports.count", { n: byMembers })}
                    </span>
                  ) : null}
                  {it.reasons.map((r) => (
                    <span key={r} className="rounded-full border border-glitch-border px-2 py-0.5 text-glitch-muted">
                      {t(`workspace.reportReason.${r}`)}
                    </span>
                  ))}
                  {name ? (
                    <span className="inline-flex items-center gap-0.5 text-glitch-muted">
                      <Hash className="size-3" aria-hidden />
                      {name}
                    </span>
                  ) : null}
                  <span className="ml-auto text-glitch-muted">{fmt.relative(it.created_at)}</span>
                </div>
                <div className="mt-3 flex gap-3">
                  <UserAvatar name={author?.displayName ?? "?"} dicebearSeed={author?.avatarSeed ?? null} size="sm" />
                  <div className="min-w-0 flex-1">
                    <p className="text-sm font-semibold">{author?.displayName ?? "—"}</p>
                    {m && !m.deleted ? (
                      <p className="mt-0.5 whitespace-pre-wrap break-words text-sm text-glitch-text/90">{m.body}</p>
                    ) : (
                      <p className="mt-0.5 text-sm italic text-glitch-muted">{t("moderation.reports.deletedMessage")}</p>
                    )}
                    {it.ai?.appealed_at ? (
                      <p className="mt-2 rounded-lg border border-amber-400/30 bg-amber-400/5 px-2.5 py-1.5 text-xs text-amber-200" data-testid="report-appeal">
                        <span className="font-semibold">{t("moderation.reports.appealed")}</span>
                        {it.ai.appeal_note ? <>: {it.ai.appeal_note}</> : null}
                      </p>
                    ) : null}
                    {it.latest_note ? (
                      <p className="mt-2 rounded-lg bg-glitch-surface/60 px-2.5 py-1.5 text-xs text-glitch-muted">
                        <span className="font-semibold text-glitch-text/80">{t("moderation.reports.latestNote")}: </span>
                        {it.latest_note}
                      </p>
                    ) : null}
                  </div>
                </div>
                {state === "OPEN" ? (
                  <div className="mt-3 flex justify-end gap-2">
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      data-testid="report-dismiss"
                      disabled={busy === it.id}
                      onClick={() => decide(it, "DISMISS")}
                    >
                      <CheckCircle2 className="mr-1.5 size-3.5" aria-hidden />
                      {hidden ? t("moderation.reports.restore") : t("moderation.reports.dismiss")}
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      data-testid="report-delete"
                      disabled={busy === it.id || !m || m.deleted}
                      onClick={() => decide(it, "DELETE_MESSAGE")}
                      onBlur={() => setArmed((a) => (a === it.id ? null : a))}
                      className="bg-rose-500 text-white hover:bg-rose-500/90"
                    >
                      {busy === it.id ? <Loader2 className="mr-1.5 size-3.5 animate-spin" aria-hidden /> : <Trash2 className="mr-1.5 size-3.5" aria-hidden />}
                      {armed === it.id ? t("moderation.reports.deleteConfirm") : t("moderation.reports.delete")}
                    </Button>
                  </div>
                ) : it.resolved_at ? (
                  <p className="mt-2 text-right text-xs text-glitch-muted">
                    {t("moderation.reports.decided", { when: fmt.relative(it.resolved_at) })}
                  </p>
                ) : null}
              </article>
            );
          })
        )}
        {q.hasNextPage ? (
          <div className="flex justify-center">
            <Button type="button" variant="ghost" size="sm" disabled={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>
              {t("moderation.reports.loadMore")}
            </Button>
          </div>
        ) : null}
      </div>
    </section>
  );
}
