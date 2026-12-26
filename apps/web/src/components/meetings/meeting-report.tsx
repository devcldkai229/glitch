"use client";

import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  Check,
  History,
  Loader2,
  Megaphone,
  NotebookPen,
  RotateCcw,
  Square,
  Trash2,
  Volume2,
  X,
} from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";

import { EmptyState, ErrorState, PageSkeleton } from "@/components/common/states";
import { MeetingAnswer, MeetingAskBox } from "@/components/meetings/meeting-ask";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { guessLanguage, speak, speechSupported, stopSpeaking } from "@/lib/interpreter/speech";
import { cn } from "@/lib/utils";
import {
  briefingAudio,
  confirmItem,
  setItemDone,
  deleteMeeting,
  meetingReport,
  meetingTranscript,
  publishMeeting,
  type AnswerWire,
  type ItemMove,
  type MeetingItemWire,
  type MeetingReportWire,
} from "@/lib/voice-memory/api";
import { clock, CLOSED_STATES, groupItems, itemMoves, LIVE_STATUSES, splitCitations, stripCitations } from "@/lib/voice-memory/notes";

const KINDS = ["DECISION", "ACTION", "QUESTION", "TOPIC"] as const;
const WORKING = new Set([...LIVE_STATUSES, "FINALIZING"]);

/** One meeting's notes (AI-11 §8): cut by Voice Memory to what this reader may see. */
export function MeetingReport({ sessionId }: { sessionId: string }) {
  const t = useT();
  const q = useQuery({
    queryKey: ["voice-memory", "report", sessionId],
    queryFn: () => meetingReport(sessionId),
    refetchInterval: (query) => (query.state.data && WORKING.has(query.state.data.session.status) ? 5_000 : false),
    retry: (n, e) => !(e instanceof BffError && (e.status === 403 || e.status === 404)) && n < 2,
  });
  if (q.isPending) return <PageSkeleton />;
  if (q.isError) {
    const e = q.error;
    if (e instanceof BffError && (e.status === 403 || e.status === 404)) {
      return <EmptyState icon={NotebookPen} title={t("meeting.report.notFound")} description={t("meeting.report.notFoundBody")} />;
    }
    return <ErrorState description={t("meeting.error")} onRetry={() => void q.refetch()} />;
  }
  return <ReportBody data={q.data} />;
}

function ReportBody({ data }: { data: MeetingReportWire }) {
  const t = useT();
  const f = useFormat();
  const qc = useQueryClient();
  const router = useRouter();
  const s = data.session;
  const content = data.report?.content ?? null;
  const groups = groupItems(data.items);
  const byId = new Map(data.items.map((i) => [i.id, i]));
  const [answer, setAnswer] = useState<AnswerWire | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [speaking, setSpeaking] = useState(false);
  const audio = useRef<HTMLAudioElement | null>(null);
  useEffect(() => () => audio.current?.pause(), []);
  const key = ["voice-memory", "report", s.id];
  const done = s.status === "READY" || s.status === "PARTIAL";

  const onError = (e: unknown) => {
    const code = e instanceof BffError ? e.code : "";
    setNotice(code === "conflict" || code === "invalid_transition" ? t("meeting.report.conflict") : t("meeting.error"));
    void qc.invalidateQueries({ queryKey: key });
  };
  const move = useMutation({
    mutationFn: ({ item, to }: { item: MeetingItemWire; to: ItemMove }) => confirmItem(s.id, item, to),
    onSuccess: (item) => {
      setNotice(null);
      qc.setQueryData<MeetingReportWire>(key, (cur) =>
        cur ? { ...cur, items: cur.items.map((i) => (i.id === item.id ? item : i)) } : cur,
      );
    },
    onError,
  });
  const tick = useMutation({
    mutationFn: (item: MeetingItemWire) => setItemDone(s.id, item, !item.done),
    onSuccess: (item) => {
      setNotice(null);
      qc.setQueryData<MeetingReportWire>(key, (cur) =>
        cur ? { ...cur, items: cur.items.map((i) => (i.id === item.id ? item : i)) } : cur,
      );
      void qc.invalidateQueries({ queryKey: ["voice-memory", "my-actions"] });
    },
    onError: (e: unknown) =>
      e instanceof BffError && e.code === "not_trackable" ? setNotice(t("meeting.actions.notYours")) : onError(e),
  });
  const publish = useMutation({
    mutationFn: () => publishMeeting(s.id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: key }),
    onError,
  });
  const remove = useMutation({
    mutationFn: () => deleteMeeting(s.id),
    onSuccess: () => router.push(`/app/meetings/channels/${s.channel_id}`),
    onError,
  });

  const title = content?.title || s.title || t("meeting.report.untitled");
  const briefing = [
    title,
    content?.summary ? stripCitations(content.summary) : "",
    ...groups.DECISION.filter((i) => !CLOSED_STATES.has(i.state)).map((i) => `${t("meeting.kind.DECISION")}: ${i.statement}`),
    ...groups.ACTION.filter((i) => !CLOSED_STATES.has(i.state)).map((i) => `${t("meeting.kind.ACTION")}: ${i.statement}`),
  ]
    .filter(Boolean)
    .join(". ");
  const readAloud = async () => {
    if (speaking) {
      audio.current?.pause();
      audio.current = null;
      stopSpeaking();
      setSpeaking(false);
      return;
    }
    setSpeaking(true);
    // Server voice first (same text the reader may see, built by Voice Memory); browser voice otherwise.
    const wav = await briefingAudio(s.id);
    if (wav) {
      const src = URL.createObjectURL(wav);
      const player = new Audio(src);
      const done = () => {
        URL.revokeObjectURL(src);
        if (audio.current === player) audio.current = null;
        setSpeaking(false);
      };
      player.onended = done;
      player.onerror = done;
      audio.current = player;
      try {
        await player.play();
        return;
      } catch {
        done();
        setSpeaking(true);
      }
    }
    await speak(briefing, guessLanguage(briefing, "vi"), () => setSpeaking(false));
  };

  return (
    <div className="mx-auto w-full max-w-4xl space-y-5 px-4 py-6" data-testid="meeting-report">
      <header className="space-y-2">
        <div className="flex flex-wrap items-center gap-2">
          <NotebookPen className="size-5 text-glitch-accent" aria-hidden />
          <h1 className="font-display text-xl font-semibold text-glitch-text">{title}</h1>
          <StatusPill status={s.status} />
          {s.visibility === "CHANNEL" ? (
            <span className="rounded-full bg-glitch-success/15 px-2 py-0.5 text-[11px] font-semibold text-glitch-success">
              {t("meeting.report.published")}
            </span>
          ) : null}
        </div>
        <p className="text-xs text-glitch-muted">
          {f.dateTime(s.started_at ?? s.created_at)}
          {data.coverage ? ` · ${clock(data.coverage.last_ms)}` : ""}
          {` · ${t("meeting.report.participants", { count: data.participants.length })}`}
          {s.retain_until ? ` · ${t("meeting.report.retainUntil", { date: f.date(s.retain_until) })}` : ""}
        </p>
        <div className="flex flex-wrap items-center gap-2">
          {speechSupported() && briefing ? (
            <Button type="button" size="sm" variant="outline" onClick={() => void readAloud()} aria-pressed={speaking}>
              {speaking ? <Square className="size-4" aria-hidden /> : <Volume2 className="size-4" aria-hidden />}
              {speaking ? t("meeting.report.stopReading") : t("meeting.report.readAloud")}
            </Button>
          ) : null}
          <Link href={`/app/meetings/channels/${s.channel_id}`} className={buttonVariants({ variant: "ghost", size: "sm" })}>
            <History className="size-4" aria-hidden />
            {t("meeting.history.title")}
          </Link>
          {data.access.can_manage && done && s.visibility !== "CHANNEL" ? (
            <Button type="button" size="sm" variant="outline" disabled={publish.isPending} onClick={() => publish.mutate()}>
              {publish.isPending ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : <Megaphone className="size-4" aria-hidden />}
              {t("meeting.report.publish")}
            </Button>
          ) : null}
          {data.access.can_manage && !WORKING.has(s.status) ? (
            <Button type="button" size="sm" variant="ghost" className="text-glitch-danger" onClick={() => setConfirmDelete(true)}>
              <Trash2 className="size-4" aria-hidden />
              {t("meeting.report.delete")}
            </Button>
          ) : null}
        </div>
        {notice ? (
          <p className="text-xs text-glitch-warning" role="status">
            {notice}
          </p>
        ) : null}
      </header>

      {WORKING.has(s.status) ? (
        <p className="flex items-center gap-2 rounded-lg border border-glitch-border/70 bg-glitch-surface/60 px-3 py-2 text-sm text-glitch-muted" role="status">
          <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden />
          {t(s.status === "FINALIZING" ? "meeting.report.finalizing" : "meeting.report.live")}
        </p>
      ) : null}
      {data.access.scope === "PRESENT_ONLY" && !data.access.summary_visible ? (
        <p className="rounded-lg border border-glitch-border/70 bg-glitch-surface/60 px-3 py-2 text-xs text-glitch-muted">
          {t("meeting.report.partialView")}
        </p>
      ) : null}

      {content?.summary ? (
        <section aria-labelledby="mr-summary" className="space-y-1.5">
          <h2 id="mr-summary" className="text-sm font-semibold text-glitch-text">
            {t("meeting.report.summary")}
          </h2>
          <p className="leading-relaxed text-glitch-text">
            {splitCitations(content.summary).map((p, i) => {
              if (!("ref" in p)) return <span key={i}>{p.text}</span>;
              const item = byId.get(content.citations[p.ref] ?? "");
              return item ? (
                <a
                  key={i}
                  href={`#item-${item.id}`}
                  className="mx-0.5 align-super text-[10px] font-semibold text-glitch-accent hover:underline"
                  title={item.statement}
                >
                  {p.ref.slice(1)}
                </a>
              ) : null;
            })}
          </p>
          <p className="text-[10px] text-glitch-muted">{t("meeting.aiGenerated")}</p>
        </section>
      ) : null}

      <div className="grid gap-4 md:grid-cols-2">
        {KINDS.map((k) => (
          <section key={k} aria-labelledby={`mr-${k}`} className="rounded-xl border border-glitch-border/70 bg-glitch-surface/60 p-3">
            <h2 id={`mr-${k}`} className="mb-2 text-sm font-semibold text-glitch-text">
              {t(`meeting.group.${k}`)} <span className="text-glitch-muted">({groups[k].length})</span>
            </h2>
            {groups[k].length === 0 ? (
              <p className="text-xs text-glitch-muted">{t("meeting.report.noneYet")}</p>
            ) : (
              <ul className="space-y-2">
                {groups[k].map((i) => (
                  <ItemRow
                    key={i.id}
                    item={i}
                    busy={move.isPending || tick.isPending}
                    onMove={(to) => move.mutate({ item: i, to })}
                    onTick={() => tick.mutate(i)}
                  />
                ))}
              </ul>
            )}
          </section>
        ))}
      </div>

      {content && content.chapters.length > 0 ? (
        <section aria-labelledby="mr-chapters" className="space-y-2">
          <h2 id="mr-chapters" className="text-sm font-semibold text-glitch-text">
            {t("meeting.report.chapters")}
          </h2>
          <ol className="space-y-2">
            {content.chapters.map((c) => (
              <li key={c.window} className="text-sm">
                <span className="mr-2 font-mono text-xs text-glitch-muted">
                  {clock(c.start_ms)}–{clock(c.end_ms)}
                </span>
                {c.title ? <span className="font-semibold text-glitch-text">{c.title}. </span> : null}
                <span className="text-glitch-muted">{c.notes}</span>
              </li>
            ))}
          </ol>
        </section>
      ) : null}

      <section aria-labelledby="mr-ask" className="space-y-2">
        <h2 id="mr-ask" className="text-sm font-semibold text-glitch-text">
          {t("meeting.ask.title")}
        </h2>
        {answer ? <MeetingAnswer answer={answer} onClose={() => setAnswer(null)} /> : null}
        <MeetingAskBox sessionId={s.id} onAnswer={setAnswer} />
      </section>

      {data.coverage ? <Coverage data={data} /> : null}
      <Transcript sessionId={s.id} />

      <Dialog open={confirmDelete} onOpenChange={setConfirmDelete}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("meeting.report.deleteTitle")}</DialogTitle>
            <DialogDescription>{t("meeting.report.deleteBody")}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setConfirmDelete(false)}>
              {t("meeting.report.cancel")}
            </Button>
            <Button type="button" variant="destructive" disabled={remove.isPending} aria-busy={remove.isPending} onClick={() => remove.mutate()}>
              {remove.isPending ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : null}
              {t("meeting.report.delete")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

export function StatusPill({ status }: { status: string }) {
  const t = useT();
  const tone =
    status === "READY"
      ? "bg-glitch-success/15 text-glitch-success"
      : status === "ACTIVE"
        ? "bg-glitch-danger/15 text-glitch-danger"
        : status === "FAILED"
          ? "bg-glitch-danger/15 text-glitch-danger"
          : "bg-glitch-warning/15 text-glitch-warning";
  return <span className={cn("rounded-full px-2 py-0.5 text-[11px] font-semibold", tone)}>{t(`meeting.status.${status}`)}</span>;
}

function ItemRow({
  item,
  busy,
  onMove,
  onTick,
}: {
  item: MeetingItemWire;
  busy: boolean;
  onMove: (to: ItemMove) => void;
  onTick: () => void;
}) {
  const t = useT();
  const closed = CLOSED_STATES.has(item.state) || Boolean(item.done);
  const trackable = item.kind === "ACTION" && item.state === "CONFIRMED";
  return (
    <li id={`item-${item.id}`} className="scroll-mt-20 text-sm">
      <p className={cn("leading-snug", closed ? "text-glitch-muted line-through" : "text-glitch-text")}>{item.statement}</p>
      <div className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-glitch-muted">
        <span className="font-mono">{clock(item.first_ms)}</span>
        <span className="font-semibold">{t(`meeting.state.${item.state}`)}</span>
        {item.assignee ? <span>{t("meeting.report.assignee", { name: item.assignee })}</span> : null}
        {item.due_phrase ? <span>{t("meeting.report.due", { due: item.due_phrase })}</span> : null}
        {itemMoves(item.kind, item.state).map((to) => (
          <button
            key={to}
            type="button"
            disabled={busy}
            onClick={() => onMove(to)}
            className={cn(
              "inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 font-semibold disabled:opacity-50",
              to === "CONFIRMED" || to === "CONFIRMED_BY_USER"
                ? "bg-glitch-success/15 text-glitch-success hover:bg-glitch-success/25"
                : "bg-glitch-surface-2 text-glitch-muted hover:text-glitch-text",
            )}
          >
            {to === "CONFIRMED" || to === "CONFIRMED_BY_USER" ? <Check className="size-3" aria-hidden /> : <X className="size-3" aria-hidden />}
            {t(`meeting.move.${to}`)}
          </button>
        ))}
        {trackable ? (
          <button
            type="button"
            disabled={busy}
            onClick={onTick}
            aria-pressed={Boolean(item.done)}
            className="inline-flex items-center gap-0.5 rounded bg-glitch-surface-2 px-1.5 py-0.5 font-semibold text-glitch-muted hover:text-glitch-text disabled:opacity-50"
          >
            {item.done ? <RotateCcw className="size-3" aria-hidden /> : <Check className="size-3" aria-hidden />}
            {t(item.done ? "meeting.actions.reopen" : "meeting.actions.markDone")}
          </button>
        ) : null}
      </div>
    </li>
  );
}

function Coverage({ data }: { data: MeetingReportWire }) {
  const t = useT();
  const c = data.coverage!;
  const gaps = Object.entries(c.gaps);
  return (
    <section aria-labelledby="mr-coverage" className="space-y-1.5">
      <h2 id="mr-coverage" className="text-sm font-semibold text-glitch-text">
        {t("meeting.report.coverage")}
      </h2>
      <p className="text-xs text-glitch-muted">
        {t("meeting.report.coverageLine", { segments: c.segments, speech: clock(c.speech_ms), span: clock(c.last_ms) })}
      </p>
      {gaps.length > 0 ? (
        <ul className="space-y-0.5 text-xs text-glitch-warning">
          {gaps.map(([reason, g]) => (
            <li key={reason} className="flex items-center gap-1.5">
              <AlertTriangle className="size-3.5" aria-hidden />
              {t(`meeting.gap.${reason}`)} · {g.count} · {clock(g.ms)}
            </li>
          ))}
        </ul>
      ) : null}
    </section>
  );
}

function Transcript({ sessionId }: { sessionId: string }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const q = useInfiniteQuery({
    queryKey: ["voice-memory", "transcript", sessionId],
    queryFn: ({ pageParam }) => meetingTranscript(sessionId, pageParam),
    initialPageParam: 0,
    getNextPageParam: (last) => last.next_from_ms ?? undefined,
    enabled: open,
  });
  const segments = q.data?.pages.flatMap((p) => p.segments) ?? [];
  return (
    <section aria-labelledby="mr-transcript" className="space-y-2">
      <div className="flex items-center gap-2">
        <h2 id="mr-transcript" className="text-sm font-semibold text-glitch-text">
          {t("meeting.report.transcript")}
        </h2>
        <Button type="button" size="sm" variant="ghost" onClick={() => setOpen((o) => !o)} aria-expanded={open}>
          {open ? t("meeting.report.hideTranscript") : t("meeting.report.showTranscript")}
        </Button>
      </div>
      {!open ? null : q.isPending ? (
        <Loader2 className="size-4 text-glitch-muted motion-safe:animate-spin" aria-hidden />
      ) : q.isError ? (
        <ErrorState description={t("meeting.error")} onRetry={() => void q.refetch()} />
      ) : segments.length === 0 ? (
        <p className="text-xs text-glitch-muted">{t("meeting.report.noTranscript")}</p>
      ) : (
        <>
          <ol className="space-y-1 rounded-lg border border-glitch-border/70 bg-glitch-surface/60 p-3">
            {segments.map((seg) => (
              <li key={seg.segment_id} className="text-sm leading-snug">
                <span className="mr-2 font-mono text-[11px] text-glitch-muted">{clock(seg.start_ms)}</span>
                <span className="mr-1.5 font-semibold text-glitch-accent">{seg.speaker}</span>
                <span className="text-glitch-text">{seg.text}</span>
              </li>
            ))}
          </ol>
          {q.hasNextPage ? (
            <Button type="button" size="sm" variant="outline" disabled={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>
              {q.isFetchingNextPage ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : null}
              {t("meeting.report.more")}
            </Button>
          ) : null}
        </>
      )}
    </section>
  );
}
