"use client";

import { Mic, Square } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { useT } from "@/i18n/provider";
import { classifyMediaError } from "@/lib/voice/media-errors";
import { cn } from "@/lib/utils";
import { useVoiceStore } from "@/stores/voice-store";

/**
 * "Is my microphone working?": opens the selected input with the same
 * processing as calls, shows a live level meter, and can play the voice back
 * through the selected output (headphones recommended). Everything stops when
 * the test stops or the dialog closes.
 */
export function MicTest() {
  const t = useT();
  const prefs = useVoiceStore((s) => s.prefs);
  const [stream, setStream] = useState<MediaStream | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loopback, setLoopback] = useState(false);
  const [heard, setHeard] = useState(false);
  const bar = useRef<HTMLDivElement>(null);
  const audio = useRef<HTMLAudioElement>(null);

  // Meter: one analyser, direct style writes (no render per frame).
  useEffect(() => {
    if (!stream) return;
    const ctx = new AudioContext();
    void ctx.resume();
    const src = ctx.createMediaStreamSource(stream);
    const an = ctx.createAnalyser();
    an.fftSize = 1024;
    src.connect(an);
    const buf = new Float32Array(new ArrayBuffer(an.fftSize * 4));
    let raf = 0;
    let peakSeen = false;
    const tick = () => {
      an.getFloatTimeDomainData(buf);
      let s = 0;
      for (let i = 0; i < buf.length; i++) s += buf[i] * buf[i];
      const level = Math.min(1, Math.sqrt(Math.sqrt(s / buf.length)) * 2.6);
      if (bar.current) bar.current.style.transform = `scaleX(${level.toFixed(3)})`;
      if (level > 0.35 && !peakSeen) {
        peakSeen = true;
        setHeard(true);
      }
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => {
      cancelAnimationFrame(raf);
      src.disconnect();
      void ctx.close();
      stream.getTracks().forEach((tr) => tr.stop());
    };
  }, [stream]);

  // Loopback through the chosen speaker.
  useEffect(() => {
    const el = audio.current;
    if (!el) return;
    el.srcObject = loopback ? stream : null;
    const sink = prefs.outputDeviceId;
    const withSink = el as HTMLAudioElement & { setSinkId?: (id: string) => Promise<void> };
    if (loopback && sink && withSink.setSinkId) void withSink.setSinkId(sink).catch(() => undefined);
    if (loopback) void el.play().catch(() => undefined);
  }, [loopback, stream, prefs.outputDeviceId]);

  const start = async () => {
    setError(null);
    setHeard(false);
    try {
      const s = await navigator.mediaDevices.getUserMedia({
        audio: {
          deviceId: prefs.inputDeviceId ? { exact: prefs.inputDeviceId } : undefined,
          echoCancellation: prefs.echoCancellation,
          noiseSuppression: prefs.noiseSuppression,
          autoGainControl: prefs.autoGainControl,
        },
      });
      setStream(s);
    } catch (err) {
      const kind = classifyMediaError(err, "mic");
      setError(t(`voice.mic.${kind === "cancelled" ? "unknown" : kind}`));
    }
  };
  const stop = () => {
    setLoopback(false);
    setStream(null);
  };

  return (
    <div className="space-y-2 rounded-lg border border-glitch-border/70 p-3">
      <div className="flex items-center justify-between gap-3">
        <div className="min-w-0">
          <p className="text-sm text-glitch-text">{t("voice.micTest.title")}</p>
          <p className="text-xs text-glitch-muted">{t("voice.micTest.hint")}</p>
        </div>
        <button
          type="button"
          onClick={stream ? stop : () => void start()}
          className={cn(
            "inline-flex shrink-0 items-center gap-1.5 rounded-md px-3 py-1.5 text-sm font-medium outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
            stream ? "bg-glitch-danger/15 text-glitch-danger hover:bg-glitch-danger/25" : "bg-glitch-surface-2 text-glitch-text hover:bg-glitch-surface-2/70",
          )}
        >
          {stream ? <Square className="size-3.5" aria-hidden /> : <Mic className="size-3.5" aria-hidden />}
          {stream ? t("voice.micTest.stop") : t("voice.micTest.start")}
        </button>
      </div>
      <div className="h-2 overflow-hidden rounded-full bg-glitch-surface-2" aria-hidden>
        <div ref={bar} className="h-full origin-left bg-glitch-success transition-transform duration-75" style={{ transform: "scaleX(0)" }} />
      </div>
      {stream ? (
        <div className="flex items-center justify-between gap-3">
          <p className={cn("text-xs", heard ? "text-glitch-success" : "text-glitch-muted")} role="status">
            {heard ? t("voice.micTest.ok") : t("voice.micTest.speak")}
          </p>
          <label className="flex items-center gap-2 text-xs text-glitch-muted">
            <input type="checkbox" checked={loopback} onChange={(e) => setLoopback(e.target.checked)} className="accent-[var(--glitch-accent)]" />
            {t("voice.micTest.loopback")}
          </label>
        </div>
      ) : null}
      {error ? <p className="text-xs text-glitch-danger">{error}</p> : null}
      <audio ref={audio} hidden />
    </div>
  );
}
