"use client";

import { useEffect, useRef, useState } from "react";
import { Loader2, VolumeX } from "lucide-react";

import { playbackGrant } from "@/hooks/live/use-live";
import { useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

/**
 * LL-HLS player (hls.js, plain HLS fallback inside hls.js; native HLS on
 * Safari). Every playlist / segment request carries the short-lived playback
 * grant; the grant is renewed before it expires. Starts muted (autoplay rules).
 */
/** `fill`: take the whole parent (full screen) instead of a 16:9 / 9:16 box. */
export function LivePlayer({ broadcastId, portrait = false, fill = false }: { broadcastId: string; portrait?: boolean; fill?: boolean }) {
  const t = useT();
  const video = useRef<HTMLVideoElement>(null);
  const grant = useRef("");
  const [status, setStatus] = useState<"loading" | "playing" | "error">("loading");
  const [muted, setMuted] = useState(true);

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

    const start = async () => {
      try {
        const pb = await playbackGrant(broadcastId, ctl.signal);
        grant.current = pb.grant;
        const ms = new Date(pb.expires_at).getTime() - Date.now() - 60_000;
        renew = window.setTimeout(() => void refresh(), Math.max(30_000, ms));
        const mod = await import("hls.js");
        const Hls = mod.default;
        if (Hls.isSupported()) {
          hls = new Hls({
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
    void start();
    return () => {
      ctl.abort();
      window.clearTimeout(renew);
      window.clearTimeout(retry);
      hls?.destroy();
    };
  }, [broadcastId]);

  return (
    <div className={cn("relative overflow-hidden bg-black", fill ? "size-full" : portrait ? "mx-auto aspect-[9/16] max-h-[78svh] rounded-2xl" : "aspect-video w-full rounded-2xl")}>
      <video
        ref={video}
        className="size-full object-contain"
        playsInline
        muted={muted}
        autoPlay
        aria-label={t("live.title")}
        data-testid="live-video"
      />
      {status !== "playing" ? (
        <div className="absolute inset-0 grid place-items-center text-sm text-white/80" aria-live="polite">
          <span className="inline-flex items-center gap-2">
            <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden />
            {status === "error" ? t("live.player.error") : t("live.player.loading")}
          </span>
        </div>
      ) : null}
      {muted && status === "playing" ? (
        <button
          type="button"
          onClick={() => setMuted(false)}
          className="absolute bottom-3 left-3 inline-flex items-center gap-1.5 rounded-full bg-black/70 px-3 py-1.5 text-xs text-white outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          <VolumeX className="size-3.5" aria-hidden /> {t("live.player.unmute")}
        </button>
      ) : null}
    </div>
  );
}
