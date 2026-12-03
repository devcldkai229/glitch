"use client";

import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { Check, ListTodo, Loader2, RotateCcw } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { EmptyState, ErrorState, ListSkeleton } from "@/components/common/states";
import { Button } from "@/components/ui/button";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { cn } from "@/lib/utils";
import { myActionItems, setItemDone, type MyActionWire } from "@/lib/voice-memory/api";

type Tab = "open" | "done";

/** Confirmed meeting action items assigned to me (AI-11 follow-up, kept inside Voice Memory). */
export function MeetingActions() {
  const t = useT();
  const f = useFormat();
  const qc = useQueryClient();
  const [tab, setTab] = useState<Tab>("open");
  const [notice, setNotice] = useState<string | null>(null);
  const q = useInfiniteQuery({
    queryKey: ["voice-memory", "my-actions", tab],
    queryFn: ({ pageParam }) => myActionItems(tab, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.next_cursor,
  });
  const toggle = useMutation({
    mutationFn: (i: MyActionWire) => setItemDone(i.session.id, i, !i.done),
    onSuccess: () => {
      setNotice(null);
      void qc.invalidateQueries({ queryKey: ["voice-memory", "my-actions"] });
    },
    onError: (e) => {
      const code = e instanceof BffError ? e.code : "";
      setNotice(
        code === "not_trackable"
          ? t("meeting.actions.notYours")
          : code === "conflict"
            ? t("meeting.report.conflict")
            : t("meeting.error"),
      );
      void qc.invalidateQueries({ queryKey: ["voice-memory", "my-actions"] });
    },
  });
  const items = q.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <div className="mx-auto w-full max-w-3xl space-y-4 px-4 py-6" data-testid="meeting-actions">
      <div className="space-y-1">
        <h1 className="flex items-center gap-2 font-display text-xl font-semibold text-glitch-text">
          <ListTodo className="size-5 text-glitch-accent" aria-hidden />
          {t("meeting.actions.title")}
        </h1>
        <p className="text-sm text-glitch-muted">{t("meeting.actions.subtitle")}</p>
      </div>
      <div role="tablist" aria-label={t("meeting.actions.title")} className="flex gap-1">
        {(["open", "done"] as const).map((k) => (
          <button
            key={k}
            type="button"
            role="tab"
            aria-selected={tab === k}
            onClick={() => setTab(k)}
            className={cn(
              "rounded-md px-3 py-1.5 text-sm font-semibold focus-visible:outline-2 focus-visible:outline-glitch-accent",
              tab === k ? "bg-glitch-surface-2 text-glitch-text" : "text-glitch-muted hover:text-glitch-text",
            )}
          >
            {t(`meeting.actions.${k}`)}
          </button>
        ))}
      </div>
      {notice ? (
        <p role="status" className="text-sm text-glitch-muted">
          {notice}
        </p>
      ) : null}
      {q.isPending ? (
        <ListSkeleton rows={4} avatar={false} />
      ) : q.isError ? (
        <ErrorState description={t("meeting.error")} onRetry={() => void q.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState
          icon={ListTodo}
          title={t(tab === "open" ? "meeting.actions.emptyOpen" : "meeting.actions.emptyDone")}
          description={t(tab === "open" ? "meeting.actions.emptyOpenBody" : "meeting.actions.emptyDoneBody")}
        />
      ) : (
        <>
          <ul className="divide-y divide-glitch-border/60 rounded-xl border border-glitch-border/70 bg-glitch-surface/60">
            {items.map((i) => (
              <li key={i.id} className="flex items-start gap-3 px-4 py-3">
                <div className="min-w-0 flex-1 space-y-0.5">
                  <p className={cn("text-sm leading-snug", i.done ? "text-glitch-muted line-through" : "text-glitch-text")}>
                    {i.statement}
                  </p>
                  <p className="text-xs text-glitch-muted">
                    {i.due_phrase ? `${t("meeting.report.due", { due: i.due_phrase })} · ` : ""}
                    <Link
                      href={`/app/meetings/${i.session.id}#item-${i.id}`}
                      className="underline-offset-2 hover:text-glitch-text hover:underline"
                    >
                      {t("meeting.actions.fromMeeting", { title: i.session.title || t("meeting.report.untitled") })}
                    </Link>
                    {i.session.started_at ? ` · ${f.dateTime(i.session.started_at)}` : ""}
                  </p>
                </div>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={toggle.isPending}
                  onClick={() => toggle.mutate(i)}
                >
                  {i.done ? <RotateCcw className="size-4" aria-hidden /> : <Check className="size-4" aria-hidden />}
                  {t(i.done ? "meeting.actions.reopen" : "meeting.actions.markDone")}
                </Button>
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
