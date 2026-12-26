"use client";

import { useEffect, useRef, useState } from "react";

import { useReducedMotion } from "motion/react";

import { isVideoKey, VideoMovie } from "@/components/cosmetics/video-movie";
import { bffFetch } from "@/lib/bff/client";
import { cn } from "@/lib/utils";

const SVGA_KEY = /^svga\/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/;

/** An uploaded SVGA animation (Live gift effects): "svga/<uuid>". */
export function isSvgaKey(key: string | undefined): key is string {
  return Boolean(key && SVGA_KEY.test(key));
}

/** An uploaded Live gift movie: SVGA or transparent video. */
export function isAnimationKey(key: string | undefined): key is string {
  return isSvgaKey(key) || isVideoKey(key);
}

/** Same-origin URL of the movie (Cosmetics decides who may load it). */
export function svgaUrl(key: string): string | null {
  const m = SVGA_KEY.exec(key);
  return m ? `/api/cosmetics/animations/${m[1]}` : null;
}

type Meta = { width: number; height: number; audio: { n: number; start_ms: number; offset_ms: number }[] };

/**
 * Plays an SVGA 2.x movie on a canvas with the `svga` player (decoding off
 * the main thread). `once` plays one pass then calls onDone; `loop` repeats.
 * Sounds (stored apart by Cosmetics: the frame player has no audio) play on
 * the movie's timeline while `sound` is on. Reduced motion shows the first
 * frame only. `stretch` fills the box (designer-sized gifts); otherwise the
 * canvas keeps the movie's aspect ratio.
 */
export function SvgaMovie(props: Parameters<typeof SvgaCanvas>[0]) {
  if (isVideoKey(props.asset)) {
    const { still, ...video } = props;
    void still; // a video thumbnail is its poster (GiftThumb)
    return <VideoMovie {...video} />;
  }
  return <SvgaCanvas {...props} />;
}

function SvgaCanvas({
  asset,
  mode = "once",
  sound = false,
  stretch = false,
  still = false,
  className,
  onDone,
  onReady,
}: {
  asset: string;
  mode?: "once" | "loop";
  sound?: boolean;
  stretch?: boolean;
  /** A thumbnail: one frame from the middle of the movie, no sound, no motion. */
  still?: boolean;
  className?: string;
  onDone?: () => void;
  onReady?: (size: { width: number; height: number }) => void;
}) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const reduced = useReducedMotion();
  const done = useRef(onDone);
  const ready = useRef(onReady);
  const soundOn = useRef(sound);
  const audios = useRef<HTMLAudioElement[]>([]);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    done.current = onDone;
    ready.current = onReady;
  });

  // Muting mid-movie silences what is playing; unmuting only affects new sounds.
  useEffect(() => {
    soundOn.current = sound;
    if (!sound) audios.current.forEach((a) => a.pause());
  }, [sound]);

  useEffect(() => {
    const el = canvas.current;
    // A same-origin static file ("/live/….svga": UI artwork) or an uploaded movie.
    const staticFile = asset.startsWith("/") && asset.endsWith(".svga");
    const url = staticFile ? asset : svgaUrl(asset);
    if (!el || !url) return;
    let alive = true;
    let player: import("svga").Player | null = null;
    let parser: import("svga").Parser | null = null;
    const timers: number[] = [];
    const playing = audios.current;
    const playSounds = async () => {
      try {
        const meta = await bffFetch<Meta>(`/api/gw/cosmetics/v1/animations/${url.split("/").pop()}`);
        for (const s of meta.audio) {
          timers.push(
            window.setTimeout(() => {
              if (!alive || !soundOn.current) return;
              const a = new Audio(`${url}/audio/${s.n}`);
              a.currentTime = s.offset_ms / 1000;
              a.volume = 0.85;
              playing.push(a);
              void a.play().catch(() => {});
            }, s.start_ms),
          );
        }
      } catch {
        /* a movie without its sounds is still a gift */
      }
    };
    void (async () => {
      try {
        const { Parser, Player } = await import("svga");
        parser = new Parser();
        const video = await parser.load(new URL(url, window.location.href).toString());
        if (!alive) return;
        el.width = video.size.width;
        el.height = video.size.height;
        ready.current?.({ width: video.size.width, height: video.size.height });
        player = new Player(el);
        player.setConfig({ loop: mode === "loop" ? 0 : 1, fillMode: "backwards" as never, isUseIntersectionObserver: true });
        await player.mount(video);
        if (!alive) return;
        player.onEnd = () => done.current?.();
        if (still) {
          const mid = Math.max(0, Math.floor(((video as { frames?: number }).frames ?? 2) / 2));
          player.setConfig({ startFrame: mid, endFrame: mid + 1, loop: 1 });
        } else if (reduced) {
          player.setConfig({ startFrame: 0, endFrame: 1, loop: 1 });
          window.setTimeout(() => done.current?.(), 1500);
        } else if (!staticFile) {
          void playSounds();
        }
        player.start();
      } catch {
        if (alive) {
          setFailed(true);
          done.current?.();
        }
      }
    })();
    return () => {
      alive = false;
      timers.forEach((t) => window.clearTimeout(t));
      playing.forEach((a) => a.pause());
      playing.length = 0;
      player?.destroy();
      parser?.destroy();
    };
  }, [asset, mode, reduced, still]);

  if (failed) return null;
  return <canvas ref={canvas} className={cn(stretch && "size-full", className)} data-testid="svga-movie" data-sound={sound ? "on" : "off"} aria-hidden />;
}
