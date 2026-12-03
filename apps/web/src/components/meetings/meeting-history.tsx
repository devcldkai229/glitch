"use client";

import { useInfiniteQuery } from "@tanstack/react-query";
import { ChevronRight, ListTodo, Loader2, NotebookPen } from "lucide-react";
import Link from "next/link";

import { EmptyState, ErrorState, ListSkeleton } from "@/components/common/states";
import { StatusPill } from "@/components/meetings/meeting-report";
import { Button } from "@/components/ui/button";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { meetingHistory } from "@/lib/voice-memory/api";

/** Meetings of one channel this user may open (participants, or published to the channel). */
export function MeetingHistory({ channelId }: { channelId: string }) {
  const t = useT();
  const f = useFormat();
  const q = useInfiniteQuery({
    queryKey: ["voice-memory", "history", channelId],
    queryFn: ({ pageParam }) => meetingHistory(channelId, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.next,
    retry: (n, e) => !(e instanceof BffError && (e.status === 403 || e.status === 404)) && n < 2,
  });
  const items = q.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <div className="mx-auto w-full max-w-3xl space-y-4 px-4 py-6" data-testid="meeting-history">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="flex items-center gap-2 font-display text-xl font-semibold text-glitch-text">
          <NotebookPen className="size-5 text-glitch-accent" aria-hidden />
          {t("meeting.history.title")}
        </h1>
        <Link
          href="/app/meetings/actions"
          className="inline-flex items-center gap-1 text-sm font-semibold text-glitch-accent hover:underline focus-visible:outline-2 focus-visible:outline-glitch-accent"
        >
          <ListTodo className="size-4" aria-hidden />
          {t("meeting.actions.link")}
        </Link>
      </div>
      {q.isPending ? (
        <ListSkeleton rows={4} avatar={false} />
      ) : q.isError ? (
        q.error instanceof BffError && (q.error.status === 403 || q.error.status === 404) ? (
          <EmptyState icon={NotebookPen} title={t("meeting.report.notFound")} description={t("meeting.history.noAccess")} />
        ) : (
          <ErrorState description={t("meeting.error")} onRetry={() => void q.refetch()} />
        )
      ) : items.length === 0 ? (
        <EmptyState icon={NotebookPen} title={t("meeting.history.empty")} description={t("meeting.history.emptyBody")} />
      ) : (
        <>
          <ul className="divide-y divide-glitch-border/60 rounded-xl border border-glitch-border/70 bg-glitch-surface/60">
            {items.map((m) => (
              <li key={m.id}>
                <Link
                  href={`/app/meetings/${m.id}`}
                  className="flex items-center gap-3 px-4 py-3 hover:bg-glitch-surface-2/60 focus-visible:outline-2 focus-visible:outline-glitch-accent"
                >
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-semibold text-glitch-text">{m.title || t("meeting.report.untitled")}</p>
                    <p className="text-xs text-glitch-muted">
                      {f.dateTime(m.started_at ?? m.created_at)}
                      {m.visibility === "CHANNEL" ? ` · ${t("meeting.report.published")}` : ""}
                    </p>
                  </div>
                  <StatusPill status={m.status} />
                  <ChevronRight className="size-4 text-glitch-muted" aria-hidden />
                </Link>
              </li>
            ))}
          </ul>
          {q.hasNextPage ? (
            <Button type="button" size="sm" variant="outline" disabled={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>
              {q.isFetchingNextPage ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : null}
              {t("meeting.report.more")}
            </Button>
          ) : null}
        </>
      )}
    </div>
  );
}
