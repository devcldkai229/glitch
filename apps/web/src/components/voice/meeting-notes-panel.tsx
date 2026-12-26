"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ExternalLink, Loader2, NotebookPen, ShieldCheck, X } from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";

import { MeetingAnswer, MeetingAskBox } from "@/components/meetings/meeting-ask";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { cn } from "@/lib/utils";
import {
  catchUp,
  decideMeeting,
  liveMeeting,
  meetingEventsUrl,
  meetingReport,
  requestMeeting,
  stopMeeting,
  type AnswerWire,
  type LiveMeetingWire,
  type MeetingDecision,
} from "@/lib/voice-memory/api";
import { groupItems, LIVE_STATUSES } from "@/lib/voice-memory/notes";
import { useVoiceStore } from "@/stores/voice-store";

/**
 * Meeting notes for a voice channel (AI-11 Voice Memory, GL-ADR-064).
 *
 * Anyone in the room may ask; capture starts only when everyone in the room
 * agreed (Voice Memory enforces it, this UI only asks). The live stream
 * carries status only; notes are fetched from the API, cut to what this
 * reader may see. Catch-up and Ask answers are private to the asker.
 */

const POLL_MS = 5_000;
const CATCH_UP_MS = 10 * 60_000;

function useLiveMeeting(channelId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["voice-memory", "live", channelId],
    queryFn: async () => {
      try {
        return await liveMeeting(channelId);
      } catch (e) {
        if (e instanceof BffError && (e.status === 403 || e.status === 404)) return { session: null, capture_enabled: false };
        throw e;
      }
    },
    enabled,
    refetchInterval: enabled ? POLL_MS : false,
    staleTime: 0,
  });
}

/** Refetch the notes when the metadata stream says something changed. */
function useNotesStream(session: LiveMeetingWire | null, onChange: () => void) {
  const id = session?.id ?? null;
  const granted = session?.my_decision === "GRANTED";
  useEffect(() => {
    if (!id || !granted) return;
    const es = new EventSource(meetingEventsUrl(id));
    es.addEventListener("notes", () => onChange());
    es.addEventListener("end", () => {
      onChange();
      es.close();
    });
    return () => es.close();
  }, [id, granted, onChange]);
}

export function MeetingNotesToggle({ channelId, open, onToggle }: { channelId: string; open: boolean; onToggle: () => void }) {
  const t = useT();
  const inRoom = useVoiceStore((s) => s.status === "connected" && s.target?.channelId === channelId);
  const { data } = useLiveMeeting(channelId, inRoom);
  const session = data?.session ?? null;
  const live = session && LIVE_STATUSES.has(session.status);
  if (!inRoom) return null;
  return (
    <Button
      type="button"
      size="sm"
      variant={open ? "secondary" : "ghost"}
      onClick={onToggle}
      aria-pressed={open}
      data-testid="meeting-notes-toggle"
    >
      <NotebookPen className="size-4" aria-hidden />
      {t("meeting.live.open")}
      {live ? (
        <span
          className={cn(
            "ml-0.5 size-2 rounded-full",
            session.status === "ACTIVE" ? "bg-glitch-danger motion-safe:animate-pulse" : "bg-glitch-warning",
          )}
          aria-label={t(`meeting.status.${session.status}`)}
        />
      ) : null}
    </Button>
  );
}

export function MeetingNotesPanel({
  channelId,
  open,
  onOpen,
  onClose,
}: {
  channelId: string;
  open: boolean;
  onOpen: () => void;
  onClose: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const inRoom = useVoiceStore((s) => s.status === "connected" && s.target?.channelId === channelId);
  const selfId = useVoiceStore((s) => s.selfId);
  const profiles = useVoiceStore((s) => s.profiles);
  const { data, isError } = useLiveMeeting(channelId, inRoom);
  const [notice, setNotice] = useState<string | null>(null);
  const [answer, setAnswer] = useState<AnswerWire | null>(null);
  // The last session this panel saw, so "notes ready" survives the live view going empty.
  const [lastId, setLastId] = useState<string | null>(null);

  const session = data?.session ?? null;
  const live = session && LIVE_STATUSES.has(session.status) ? session : null;
  if (session && session.id !== lastId) setLastId(session.id);
  const granted = live?.my_decision === "GRANTED";

  const report = useQuery({
    queryKey: ["voice-memory", "report", live?.id],
    queryFn: () => meetingReport(live!.id),
    enabled: Boolean(open && live && granted),
    staleTime: 0,
  });
  const liveId = live?.id ?? null;
  const refetchNotes = useCallback(() => {
    if (liveId) void qc.invalidateQueries({ queryKey: ["voice-memory", "report", liveId] });
  }, [qc, liveId]);
  useNotesStream(live, refetchNotes);

  const refresh = (s?: LiveMeetingWire | { status: string; end_reason: string | null }) => {
    if (s && !LIVE_STATUSES.has(s.status) && s.end_reason) setNotice(t(`meeting.ended.${s.end_reason}`));
    void qc.invalidateQueries({ queryKey: ["voice-memory", "live", channelId] });
  };
  const onError = (e: unknown) => {
    const code = e instanceof BffError ? e.code : "";
    setNotice(
      code === "not_in_voice"
        ? t("meeting.live.notInVoice")
        : code === "ai_disabled"
          ? t("meeting.live.aiDisabled")
          : code === "capture_disabled"
            ? t("meeting.live.captureDisabled")
            : t("meeting.error"),
    );
  };
  const ask = useMutation({ mutationFn: () => requestMeeting(channelId), onSuccess: refresh, onError });
  const decide = useMutation({
    mutationFn: ({ id, d }: { id: string; d: MeetingDecision }) => decideMeeting(id, d),
    onSuccess: refresh,
    onError,
  });
  const stop = useMutation({ mutationFn: (id: string) => stopMeeting(id), onSuccess: refresh, onError });
  const recap = useMutation({
    mutationFn: (s: LiveMeetingWire) => {
      const started = s.started_at ? Date.parse(s.started_at) : Date.now();
      return catchUp(s.id, Date.now() - started - CATCH_UP_MS);
    },
    onSuccess: setAnswer,
    onError,
  });

  const needsMyConsent = Boolean(live && live.my_decision === null);
  useEffect(() => {
    if (needsMyConsent && !open) onOpen();
  }, [needsMyConsent, open, onOpen]);

  if (!inRoom) return null;
  const requester = live ? profiles[live.requested_by]?.displayName || t("meeting.live.someone") : "";
  const iAmRequester = live?.requested_by === selfId;
  const busy = ask.isPending || decide.isPending || stop.isPending;
  const groups = groupItems(report.data?.items ?? []);
  const counts = {
    decisions: groups.DECISION.length,
    actions: groups.ACTION.length,
    questions: groups.QUESTION.length,
  };

  return (
    <>
      <Dialog open={needsMyConsent} onOpenChange={() => undefined}>
        <DialogContent showCloseButton={false} data-testid="meeting-consent">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <NotebookPen className="size-5 text-glitch-accent" aria-hidden />
              {t("meeting.consent.title")}
            </DialogTitle>
            <DialogDescription>{t("meeting.consent.body", { name: requester })}</DialogDescription>
          </DialogHeader>
          <ul className="space-y-1.5 text-xs text-glitch-muted">
            {(["what", "who", "retention"] as const).map((k) => (
              <li key={k} className="flex items-start gap-2">
                <ShieldCheck className="mt-0.5 size-3.5 shrink-0 text-glitch-success" aria-hidden />
                {t(`meeting.consent.${k}`, { days: live?.retention_days ?? 30 })}
              </li>
            ))}
          </ul>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={busy}
              onClick={() => live && decide.mutate({ id: live.id, d: "DECLINED" })}
            >
              {t("meeting.consent.decline")}
            </Button>
            <Button
              type="button"
              disabled={busy}
              aria-busy={decide.isPending}
              onClick={() => live && decide.mutate({ id: live.id, d: "GRANTED" })}
            >
              {decide.isPending ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : null}
              {t("meeting.consent.allow")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {open ? (
        <section
          className="mx-4 mb-3 flex max-h-[42%] min-h-40 flex-col rounded-xl border border-glitch-border/70 bg-glitch-surface/80 backdrop-blur-md"
          aria-label={t("meeting.live.title")}
          data-testid="meeting-notes-panel"
        >
          <header className="flex flex-wrap items-center gap-2 border-b border-glitch-border/60 px-3 py-2">
            <NotebookPen className="size-4 text-glitch-accent" aria-hidden />
            <h3 className="text-sm font-semibold text-glitch-text">{t("meeting.live.title")}</h3>
            {live ? (
              <span
                className={cn(
                  "rounded-full px-2 py-0.5 text-[11px] font-semibold",
                  live.status === "ACTIVE" ? "bg-glitch-danger/15 text-glitch-danger" : "bg-glitch-warning/15 text-glitch-warning",
                )}
                role="status"
              >
                {t(`meeting.status.${live.status}`)}
                {live.status === "AWAITING_CONSENT" && live.consent.missing > 0
                  ? ` · ${t("meeting.live.waiting", { count: live.consent.missing })}`
                  : ""}
              </span>
            ) : null}
            <div className="ml-auto flex items-center gap-1">
              {live && granted ? (
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  onClick={() => (iAmRequester ? stop.mutate(live.id) : decide.mutate({ id: live.id, d: "WITHDRAWN" }))}
                >
                  {iAmRequester ? t("meeting.live.stop") : t("meeting.live.withdraw")}
                </Button>
              ) : null}
              <button
                type="button"
                onClick={onClose}
                aria-label={t("meeting.live.close")}
                className="grid size-7 place-items-center rounded-md text-glitch-muted hover:bg-glitch-surface-2 hover:text-glitch-text"
              >
                <X className="size-4" aria-hidden />
              </button>
            </div>
          </header>

          <div className="min-h-0 flex-1 space-y-3 overflow-y-auto px-3 py-2" aria-live="polite">
            {!live ? (
              <div className="flex flex-col items-start gap-2 py-1">
                <p className="text-sm text-glitch-muted">{t("meeting.live.subtitle")}</p>
                <p className="flex items-start gap-2 text-xs text-glitch-muted">
                  <ShieldCheck className="mt-0.5 size-3.5 shrink-0 text-glitch-success" aria-hidden />
                  {t("meeting.consent.what")}
                </p>
                <div className="flex flex-wrap items-center gap-2">
                  <Button
                    type="button"
                    size="sm"
                    disabled={busy || isError || data?.capture_enabled === false}
                    onClick={() => {
                      setNotice(null);
                      ask.mutate();
                    }}
                    aria-busy={ask.isPending}
                  >
                    {ask.isPending ? (
                      <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden />
                    ) : (
                      <NotebookPen className="size-4" aria-hidden />
                    )}
                    {ask.isPending ? t("meeting.live.requesting") : t("meeting.live.request")}
                  </Button>
                  <Link
                    href={`/app/meetings/channels/${channelId}`}
                    className="inline-flex items-center gap-1 text-xs font-semibold text-glitch-muted hover:text-glitch-text hover:underline"
                  >
                    {t("meeting.history.title")}
                  </Link>
                  {lastId ? (
                    <Link
                      href={`/app/meetings/${lastId}`}
                      className="inline-flex items-center gap-1 text-xs font-semibold text-glitch-accent hover:underline"
                    >
                      {t("meeting.live.openLast")}
                      <ExternalLink className="size-3" aria-hidden />
                    </Link>
                  ) : null}
                </div>
                {data?.capture_enabled === false ? (
                  <p className="text-xs text-glitch-warning">{t("meeting.live.captureDisabled")}</p>
                ) : null}
                {notice ? <p className="text-xs text-glitch-warning" role="status">{notice}</p> : null}
                {isError ? <p className="text-xs text-glitch-warning">{t("meeting.error")}</p> : null}
              </div>
            ) : !granted ? (
              <p className="py-2 text-sm text-glitch-muted">{t("meeting.live.notParticipating")}</p>
            ) : (
              <>
                <div className="flex flex-wrap items-center gap-2 text-xs text-glitch-muted">
                  <span>{t("meeting.live.counts", counts)}</span>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    disabled={recap.isPending}
                    aria-busy={recap.isPending}
                    onClick={() => recap.mutate(live)}
                  >
                    {recap.isPending ? <Loader2 className="size-3.5 motion-safe:animate-spin" aria-hidden /> : null}
                    {t("meeting.live.catchUp")}
                  </Button>
                  <Link
                    href={`/app/meetings/${live.id}`}
                    className="ml-auto inline-flex items-center gap-1 font-semibold text-glitch-accent hover:underline"
                  >
                    {t("meeting.live.openReport")}
                    <ExternalLink className="size-3" aria-hidden />
                  </Link>
                </div>
                {report.isError ? <p className="text-xs text-glitch-warning">{t("meeting.error")}</p> : null}
                {[...groups.DECISION, ...groups.ACTION].length > 0 ? (
                  <ul className="space-y-1">
                    {[...groups.DECISION, ...groups.ACTION].slice(0, 8).map((i) => (
                      <li key={i.id} className="text-sm leading-snug">
                        <span className="mr-1.5 text-[11px] font-semibold uppercase text-glitch-accent">
                          {t(`meeting.kind.${i.kind}`)}
                        </span>
                        <span className="text-glitch-text">{i.statement}</span>
                        <span className="ml-1.5 text-[11px] text-glitch-muted">{t(`meeting.state.${i.state}`)}</span>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className="text-sm text-glitch-muted">{t("meeting.live.empty")}</p>
                )}
                {answer ? <MeetingAnswer answer={answer} onClose={() => setAnswer(null)} /> : null}
                <MeetingAskBox sessionId={live.id} onAnswer={setAnswer} />
                {notice ? <p className="text-xs text-glitch-warning" role="status">{notice}</p> : null}
              </>
            )}
          </div>
        </section>
      ) : null}
    </>
  );
}
