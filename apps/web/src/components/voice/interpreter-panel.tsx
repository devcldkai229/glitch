"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Captions, Loader2, ShieldCheck, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";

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
import { BffError, bffFetch } from "@/lib/bff/client";
import {
  captionsUrl,
  channelSession,
  decideSession,
  requestSession,
  stopSession,
  type CaptionWire,
  type SpeechDecision,
  type SpeechSessionWire,
} from "@/lib/interpreter/api";
import { cn } from "@/lib/utils";
import { useVoiceStore } from "@/stores/voice-store";

/**
 * Live captions and translation for a voice channel (AI-10 §4-§6).
 *
 * Anyone in the room may ask; capture starts only when everyone in the room
 * agreed (Interpreter enforces it, this UI only asks). Every participant sees
 * that captions are on. Captions are transient: the panel keeps the last
 * few lines in memory only.
 */

const POLL_MS = 4_000;
const MAX_LINES = 60;
const LIVE = new Set(["AWAITING_CONSENT", "STARTING", "ACTIVE", "PAUSED_CONSENT", "DEGRADED", "STOPPING"]);

type Line = {
  id: string;
  speaker: string;
  text: string;
  original?: string;
  unavailable?: boolean;
};

function useChannelSession(channelId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["interpreter", "channel-session", channelId],
    queryFn: async () => {
      try {
        return (await channelSession(channelId)).session;
      } catch (e) {
        if (e instanceof BffError && (e.status === 403 || e.status === 404)) return null;
        throw e;
      }
    },
    enabled,
    refetchInterval: enabled ? POLL_MS : false,
    staleTime: 0,
  });
}

function useProfileLanguage(enabled: boolean) {
  return useQuery({
    queryKey: ["interpreter", "languages"],
    queryFn: () => bffFetch<{ supported: string[]; profile_language: string | null }>("/api/gw/interpreter/v1/translate/languages"),
    enabled,
    staleTime: 5 * 60_000,
  });
}

/** Caption lines from the SSE stream while the session is live. */
function useCaptionStream(session: SpeechSessionWire | null, mode: "original" | "translated") {
  // Lines belong to one (session, mode): another stream reads as empty, no reset effect needed.
  const [buf, setBuf] = useState<{ stream: string; lines: Line[] }>({ stream: "", lines: [] });
  const [status, setStatus] = useState<string | null>(null);
  const profiles = useVoiceStore((s) => s.profiles);
  const profilesRef = useRef(profiles);
  useEffect(() => {
    profilesRef.current = profiles;
  }, [profiles]);
  const sessionId = session?.id ?? null;
  const granted = session?.my_decision === "GRANTED" && LIVE.has(session.status);

  const streamId = sessionId ? `${sessionId}:${mode}` : "";
  useEffect(() => {
    if (!sessionId || !granted) return;
    const stream = `${sessionId}:${mode}`;
    const es = new EventSource(captionsUrl(sessionId, mode));
    const seen = new Set<string>();
    es.addEventListener("caption", (ev) => {
      let c: CaptionWire;
      try {
        c = JSON.parse((ev as MessageEvent<string>).data) as CaptionWire;
      } catch {
        return;
      }
      const id = `${c.segment_id}:${c.type}`;
      if (seen.has(id)) return;
      seen.add(id);
      const speaker = profilesRef.current[c.participant_id]?.displayName ?? "";
      setBuf((cur) => ({
        stream,
        lines: [
          ...(cur.stream === stream ? cur.lines : []),
          {
            id,
            speaker,
            text: c.text,
            original: c.type === "translation" ? c.original : undefined,
            unavailable: c.quality_flags?.includes("TRANSLATION_UNAVAILABLE"),
          },
        ].slice(-MAX_LINES),
      }));
    });
    es.addEventListener("status", (ev) => {
      try {
        setStatus((JSON.parse((ev as MessageEvent<string>).data) as { status: string }).status);
      } catch {
        /* ignore */
      }
    });
    es.addEventListener("end", () => es.close());
    return () => es.close();
  }, [sessionId, granted, mode]);

  return { lines: buf.stream === streamId ? buf.lines : [], streamStatus: status };
}

export function InterpreterToggle({
  channelId,
  open,
  onToggle,
}: {
  channelId: string;
  open: boolean;
  onToggle: () => void;
}) {
  const t = useT();
  const inRoom = useVoiceStore((s) => s.status === "connected" && s.target?.channelId === channelId);
  const { data: session } = useChannelSession(channelId, inRoom);
  const live = session && LIVE.has(session.status);
  if (!inRoom) return null;
  return (
    <Button
      type="button"
      size="sm"
      variant={open ? "secondary" : "ghost"}
      onClick={onToggle}
      aria-pressed={open}
      data-testid="interpreter-toggle"
    >
      <Captions className="size-4" aria-hidden />
      {t("interpreter.live.open")}
      {live ? (
        <span
          className={cn(
            "ml-0.5 size-2 rounded-full",
            session.status === "ACTIVE" ? "bg-glitch-danger motion-safe:animate-pulse" : "bg-glitch-warning",
          )}
          aria-label={t(`interpreter.live.status.${session.status}`)}
        />
      ) : null}
    </Button>
  );
}

export function InterpreterPanel({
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
  const { data: session, isError } = useChannelSession(channelId, inRoom);
  const { data: langs } = useProfileLanguage(inRoom && open);
  const [mode, setMode] = useState<"original" | "translated">("translated");
  const [notice, setNotice] = useState<string | null>(null);
  const { lines, streamStatus } = useCaptionStream(session ?? null, mode);
  const bottom = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    bottom.current?.scrollIntoView({ block: "end" });
  }, [lines.length]);

  const refresh = (s?: SpeechSessionWire) => {
    if (s) {
      qc.setQueryData(["interpreter", "channel-session", channelId], LIVE.has(s.status) ? s : null);
      if (!LIVE.has(s.status) && s.end_reason) setNotice(t(`interpreter.live.ended.${s.end_reason}`));
    }
    void qc.invalidateQueries({ queryKey: ["interpreter", "channel-session", channelId] });
  };
  const onError = (e: unknown) => {
    const code = e instanceof BffError ? e.code : "";
    setNotice(
      code === "not_in_voice"
        ? t("interpreter.live.notInVoice")
        : code === "ai_disabled"
          ? t("interpreter.live.aiDisabled")
          : t("interpreter.live.error"),
    );
  };
  const ask = useMutation({ mutationFn: () => requestSession(channelId), onSuccess: refresh, onError });
  const decide = useMutation({
    mutationFn: ({ id, d }: { id: string; d: SpeechDecision }) => decideSession(id, d),
    onSuccess: refresh,
    onError,
  });
  const stop = useMutation({ mutationFn: (id: string) => stopSession(id), onSuccess: refresh, onError });

  const live = session && LIVE.has(session.status) ? session : null;
  const needsMyConsent = Boolean(live && live.my_decision === null);
  // A consent request opens the panel for everyone in the room.
  useEffect(() => {
    if (needsMyConsent && !open) onOpen();
  }, [needsMyConsent, open, onOpen]);

  if (!inRoom) return null;
  const requester = live ? profiles[live.requested_by]?.displayName || t("interpreter.live.consentRequester") : "";
  const iAmRequester = live?.requested_by === selfId;
  const busy = ask.isPending || decide.isPending || stop.isPending;
  const status = streamStatus && live && LIVE.has(streamStatus) ? streamStatus : live?.status;
  const profileLang = langs?.profile_language;

  return (
    <>
      <Dialog open={needsMyConsent} onOpenChange={() => undefined}>
        <DialogContent showCloseButton={false} data-testid="interpreter-consent">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <Captions className="size-5 text-glitch-accent" aria-hidden />
              {t("interpreter.live.consentTitle")}
            </DialogTitle>
            <DialogDescription>{t("interpreter.live.consentBody", { name: requester })}</DialogDescription>
          </DialogHeader>
          <p className="flex items-start gap-2 text-xs text-glitch-muted">
            <ShieldCheck className="mt-0.5 size-3.5 shrink-0 text-glitch-success" aria-hidden />
            {t("interpreter.live.privacy")}
          </p>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={busy}
              onClick={() => live && decide.mutate({ id: live.id, d: "DECLINED" })}
            >
              {t("interpreter.live.decline")}
            </Button>
            <Button
              type="button"
              disabled={busy}
              aria-busy={decide.isPending}
              onClick={() => live && decide.mutate({ id: live.id, d: "GRANTED" })}
            >
              {decide.isPending ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : null}
              {t("interpreter.live.allow")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {open ? (
        <section
          className="mx-4 mb-3 flex max-h-[38%] min-h-40 flex-col rounded-xl border border-glitch-border/70 bg-glitch-surface/80 backdrop-blur-md"
          aria-label={t("interpreter.live.title")}
          data-testid="interpreter-panel"
        >
          <header className="flex flex-wrap items-center gap-2 border-b border-glitch-border/60 px-3 py-2">
            <Captions className="size-4 text-glitch-accent" aria-hidden />
            <h3 className="text-sm font-semibold text-glitch-text">{t("interpreter.live.title")}</h3>
            {live && status ? (
              <span
                className={cn(
                  "rounded-full px-2 py-0.5 text-[11px] font-semibold",
                  status === "ACTIVE" ? "bg-glitch-danger/15 text-glitch-danger" : "bg-glitch-warning/15 text-glitch-warning",
                )}
                role="status"
              >
                {t(`interpreter.live.status.${status}`)}
                {status === "AWAITING_CONSENT" && live.consent.missing > 0
                  ? ` · ${t("interpreter.live.waiting", { count: live.consent.missing })}`
                  : ""}
              </span>
            ) : null}
            <div className="ml-auto flex items-center gap-1">
              {live?.my_decision === "GRANTED" ? (
                <div className="flex rounded-md border border-glitch-border/70 p-0.5" role="group">
                  {(["original", "translated"] as const).map((m) => (
                    <button
                      key={m}
                      type="button"
                      onClick={() => setMode(m)}
                      aria-pressed={mode === m}
                      className={cn(
                        "rounded px-2 py-0.5 text-[11px] font-semibold",
                        mode === m ? "bg-glitch-accent/20 text-glitch-text" : "text-glitch-muted hover:text-glitch-text",
                      )}
                    >
                      {m === "original" ? t("interpreter.live.modeOriginal") : t("interpreter.live.modeTranslated")}
                    </button>
                  ))}
                </div>
              ) : null}
              {live && live.my_decision === "GRANTED" ? (
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  onClick={() => (iAmRequester ? stop.mutate(live.id) : decide.mutate({ id: live.id, d: "WITHDRAWN" }))}
                >
                  {iAmRequester ? t("interpreter.live.stop") : t("interpreter.live.withdraw")}
                </Button>
              ) : null}
              <button
                type="button"
                onClick={onClose}
                aria-label={t("interpreter.live.close")}
                className="grid size-7 place-items-center rounded-md text-glitch-muted hover:bg-glitch-surface-2 hover:text-glitch-text"
              >
                <X className="size-4" aria-hidden />
              </button>
            </div>
          </header>

          <div className="min-h-0 flex-1 overflow-y-auto px-3 py-2" aria-live="polite">
            {!live ? (
              <div className="flex flex-col items-start gap-2 py-1">
                <p className="text-sm text-glitch-muted">{t("interpreter.live.subtitle")}</p>
                <p className="flex items-start gap-2 text-xs text-glitch-muted">
                  <ShieldCheck className="mt-0.5 size-3.5 shrink-0 text-glitch-success" aria-hidden />
                  {t("interpreter.live.privacy")}
                </p>
                <Button type="button" size="sm" disabled={busy || isError} onClick={() => { setNotice(null); ask.mutate(); }} aria-busy={ask.isPending}>
                  {ask.isPending ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : <Captions className="size-4" aria-hidden />}
                  {ask.isPending ? t("interpreter.live.requesting") : t("interpreter.live.request")}
                </Button>
                {notice ? <p className="text-xs text-glitch-warning" role="status">{notice}</p> : null}
                {isError ? <p className="text-xs text-glitch-warning">{t("interpreter.live.error")}</p> : null}
              </div>
            ) : lines.length === 0 ? (
              <p className="py-2 text-sm text-glitch-muted">
                {t("interpreter.live.empty")}
                {mode === "translated" && profileLang
                  ? ` ${t("interpreter.live.languageHint", { language: t(`interpreter.lang.${profileLang}`) })}`
                  : ""}
              </p>
            ) : (
              <ol className="space-y-1.5">
                {lines.map((l) => (
                  <li key={l.id} className="text-sm leading-snug">
                    <span className="mr-1.5 font-semibold text-glitch-accent">
                      {l.speaker || t("interpreter.live.speakerUnknown")}
                    </span>
                    <span className="text-glitch-text">{l.text}</span>
                    {l.unavailable ? (
                      <span className="ml-1.5 text-[11px] text-glitch-warning">{t("interpreter.live.unavailable")}</span>
                    ) : l.original && l.original !== l.text ? (
                      <span className="block text-xs text-glitch-muted">{l.original}</span>
                    ) : null}
                  </li>
                ))}
              </ol>
            )}
            <div ref={bottom} />
          </div>
        </section>
      ) : null}
    </>
  );
}
