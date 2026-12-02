"use client";

import { useEffect, useRef, useState } from "react";
import { Loader2, Volume2, VolumeX } from "lucide-react";

import { playbackGrant } from "@/hooks/live/use-live";
import { setLiveSound } from "@/lib/live/sound";
import { startQualityReporting } from "@/lib/rtc/quality";
import { useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

/**
 * Live player. Low-latency first: when Broadcast Control hands out a WebRTC
 * seat (small audience), the viewer subscribes straight to the stage SFU room
 * (hidden, subscribe-only; ~0.2-0.5 s glass-to-glass). Otherwise — or when
 * WebRTC fails or drops — LL-HLS (hls.js; native HLS on Safari), where every
 * playlist / segment request carries the short-lived playback grant, renewed
 * before it expires. Starts muted (autoplay rules).
 */
/**
 * The player fills its parent (the stage, or full screen).
 * - `preview`: a muted card/hero preview: LL-HLS only (never takes a WebRTC
 *   seat), smallest rendition that fits, no sound, no controls.
 * - `fit`: "contain" never crops (landscape lives, shared screens); "cover"
 *   fills a vertical stage with a camera, like a phone live.
 */
export function LivePlayer({ broadcastId, preview = false, fit = "cover" }: { broadcastId: string; preview?: boolean; fit?: "cover" | "contain" }) {
  const t = useT();
  const video = useRef<HTMLVideoElement>(null);
  const grant = useRef("");
  const [status, setStatus] = useState<"loading" | "playing" | "error">("loading");
  const [muted, setMuted] = useState(true);
  const [volume, setVolume] = useState(1);
  const [mode, setMode] = useState<"webrtc" | "hls" | "">("");
  // Vertical stage: a camera fills it (cropped at the sides, like TikTok);
  // a shared screen is shown whole.
  const [screen, setScreen] = useState(false);
  const audio = useRef<HTMLDivElement>(null);
  const room = useRef<import("livekit-client").Room | null>(null);
  const mutedRef = useRef(true);

  // Unmute: WebRTC audio elements follow, and the browser may need startAudio().
  useEffect(() => {
    if (video.current) video.current.volume = volume;
    audio.current?.querySelectorAll("audio").forEach((a) => (a.volume = volume));
  }, [volume]);

  useEffect(() => {
    mutedRef.current = muted;
    // Gift sounds follow the player: unmuting is the user gesture that lets them play.
    if (!preview) setLiveSound(!muted);
    audio.current?.querySelectorAll("audio").forEach((a) => (a.muted = muted));
    if (!muted) void room.current?.startAudio().catch(() => {});
  }, [muted, preview]);

  useEffect(() => {
    const el = video.current;
    if (!el) return;
    const ctl = new AbortController();
    let hls: import("hls.js").default | null = null;
    let renew: number | undefined;
    let retry: number | undefined;

    const withGrant = (u: string) => {
      const url = new URL(u, window.location.href);
      url.searchParams.set("grant", grant.current);
      return url.toString();
    };

    // WebRTC: show the stage (screen share first, else the first camera) and
    // play every audio track. Resolves false when nothing arrives in time.
    const startWebRTC = async (seat: { url: string; token: string }): Promise<boolean> => {
      try {
        const lk = await import("livekit-client");
        if (ctl.signal.aborted) return false;
        const r = new lk.Room({ adaptiveStream: true, dynacast: false });
        room.current = r;
        const render = () => {
          const pubs = [...r.remoteParticipants.values()].flatMap((p) => [...p.trackPublications.values()]);
          const videos = pubs.filter((p) => p.kind === lk.Track.Kind.Video && p.track);
          const main = videos.find((p) => p.source === lk.Track.Source.ScreenShare) ?? videos[0];
          setScreen(main?.source === lk.Track.Source.ScreenShare);
          if (main?.track && el.srcObject !== main.track.mediaStream) main.track.attach(el);
          const box = audio.current;
          if (box) {
            for (const p of pubs) {
              if (p.kind !== lk.Track.Kind.Audio || !p.track || box.querySelector(`[data-sid="${p.trackSid}"]`)) continue;
              const a = p.track.attach() as HTMLAudioElement;
              a.dataset.sid = p.trackSid;
              a.muted = mutedRef.current;
              box.appendChild(a);
            }
          }
          return Boolean(main?.track);
        };
        let resolveVideo: (ok: boolean) => void = () => {};
        const gotVideo = new Promise<boolean>((res) => (resolveVideo = res));
        r.on(lk.RoomEvent.TrackSubscribed, () => {
          if (render()) resolveVideo(true);
        });
        r.on(lk.RoomEvent.TrackUnsubscribed, (track) => {
          track.detach().forEach((n) => n.remove?.());
          render();
        });
        r.on(lk.RoomEvent.Disconnected, () => {
          if (ctl.signal.aborted || room.current !== r) return;
          // The stage dropped us (ended, SFU restart): fall back to LL-HLS.
          room.current = null;
          setMode("");
          setStatus("loading");
          retry = window.setTimeout(() => void start(true), 500);
        });
        await r.connect(seat.url, seat.token, { autoSubscribe: true });
        // Viewer-side quality (GL-ADR-061): stops with the room.
        r.once(lk.RoomEvent.Disconnected, startQualityReporting(r, "live"));
        if (render()) resolveVideo(true);
        const timer = window.setTimeout(() => resolveVideo(false), 8_000);
        const ok = await gotVideo;
        window.clearTimeout(timer);
        if (!ok || ctl.signal.aborted) {
          room.current = null;
          void r.disconnect();
          return false;
        }
        void el.play().catch(() => {});
        setMode("webrtc");
        setStatus("playing");
        return true;
      } catch {
        void room.current?.disconnect();
        room.current = null;
        return false;
      }
    };

    const start = async (hlsOnly = false) => {
      try {
        const pb = await playbackGrant(broadcastId, ctl.signal);
        grant.current = pb.grant;
        const ms = new Date(pb.expires_at).getTime() - Date.now() - 60_000;
        renew = window.setTimeout(() => void refresh(), Math.max(30_000, ms));
        if (!hlsOnly && pb.webrtc && (await startWebRTC(pb.webrtc))) return;
        if (ctl.signal.aborted) return;
        el.srcObject = null;
        setMode("hls");
        const mod = await import("hls.js");
        const Hls = mod.default;
        if (Hls.isSupported()) {
          hls = new Hls({
            // A preview takes the smallest rendition that fits its box.
            capLevelToPlayerSize: preview,
            maxBufferLength: preview ? 4 : 30,
            // LL-HLS: target latency comes from the playlist's PART-HOLD-BACK
            // (~0.6 s with MediaMTX). Setting liveSyncDuration(Count) here
            // would override it with whole segments.
            lowLatencyMode: true,
            // Catch up smoothly after a stall instead of drifting behind.
            // (No liveMaxLatency*: hls.js then demands liveSyncDuration*.)
            maxLiveSyncPlaybackRate: 1.5,
            backBufferLength: 10,
            xhrSetup: (xhr, url) => xhr.open("GET", withGrant(url), true),
          });
          hls.on(Hls.Events.MANIFEST_PARSED, () => {
            void el.play().catch(() => {});
            setStatus("playing");
          });
          hls.on(Hls.Events.ERROR, (_e, data) => {
            if (!data.fatal) return;
            setStatus("error");
            hls?.destroy();
            hls = null;
            retry = window.setTimeout(() => void start(), 3_000);
          });
          hls.loadSource(withGrant(pb.url));
          hls.attachMedia(el);
        } else if (el.canPlayType("application/vnd.apple.mpegurl")) {
          el.src = withGrant(pb.url);
          el.onloadedmetadata = () => {
            void el.play().catch(() => {});
            setStatus("playing");
          };
        }
      } catch {
        if (ctl.signal.aborted) return;
        setStatus("error");
        retry = window.setTimeout(() => void start(), 5_000);
      }
    };
    const refresh = async () => {
      try {
        const pb = await playbackGrant(broadcastId, ctl.signal);
        grant.current = pb.grant;
        const ms = new Date(pb.expires_at).getTime() - Date.now() - 60_000;
        renew = window.setTimeout(() => void refresh(), Math.max(30_000, ms));
      } catch {
        renew = window.setTimeout(() => void refresh(), 15_000);
      }
    };
    void start(preview);
    return () => {
      ctl.abort();
      window.clearTimeout(renew);
      window.clearTimeout(retry);
      hls?.destroy();
      void room.current?.disconnect();
      room.current = null;
    };
  }, [broadcastId, preview]);

  return (
    <div
      className={cn("relative size-full overflow-hidden", preview ? "bg-transparent" : "bg-black")}
      data-mode={mode}
      data-testid="live-player"
    >
      <div ref={audio} hidden />
      <video
        ref={video}
        className={cn("size-full", screen || fit === "contain" ? "object-contain" : "object-cover")}
        playsInline
        muted={muted}
        autoPlay
        aria-label={t("live.title")}
        data-testid="live-video"
      />
      {status !== "playing" && !preview ? (
        <div className="absolute inset-0 grid place-items-center text-sm text-white/80" aria-live="polite">
          <span className="inline-flex items-center gap-2">
            <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden />
            {status === "error" ? t("live.player.error") : t("live.player.loading")}
          </span>
        </div>
      ) : null}
      {preview ? null : muted && status === "playing" ? (
        <button
          type="button"
          onClick={() => setMuted(false)}
          className="absolute bottom-3 left-3 z-20 inline-flex items-center gap-1.5 rounded-full bg-black/70 px-3 py-1.5 text-xs text-white outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
          data-testid="live-unmute"
        >
          <VolumeX className="size-3.5" aria-hidden /> {t("live.player.unmute")}
        </button>
      ) : status === "playing" ? (
        // Volume: mute toggle and a slider that opens on hover / focus.
        <div className="group/vol absolute bottom-3 left-3 z-20 flex items-center gap-1 rounded-full bg-black/60 p-1 pr-1.5 text-white backdrop-blur-sm" data-testid="live-volume">
          <button
            type="button"
            onClick={() => setMuted(true)}
            aria-label={t("live.player.mute")}
            title={t("live.player.mute")}
            className="grid size-7 place-items-center rounded-full outline-none hover:bg-white/15 focus-visible:ring-2 focus-visible:ring-glitch-accent"
          >
            <Volume2 className="size-4" aria-hidden />
          </button>
          <input
            type="range"
            min={0}
            max={100}
            value={Math.round(volume * 100)}
            onChange={(e) => setVolume(Number(e.target.value) / 100)}
            aria-label={t("live.player.volume")}
            className="w-0 opacity-0 accent-white transition-all group-focus-within/vol:w-20 group-focus-within/vol:opacity-100 group-hover/vol:w-20 group-hover/vol:opacity-100"
          />
        </div>
      ) : null}
    </div>
  );
}
