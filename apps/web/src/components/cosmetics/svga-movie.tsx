"use client";

import { useEffect, useRef, useState } from "react";

import { useReducedMotion } from "motion/react";

const SVGA_KEY = /^svga\/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/;

/** An uploaded SVGA animation (Live gift effects): "svga/<uuid>". */
export function isSvgaKey(key: string | undefined): key is string {
  return Boolean(key && SVGA_KEY.test(key));
}

/** Same-origin URL of the movie (Cosmetics decides who may load it). */
export function svgaUrl(key: string): string | null {
  const m = SVGA_KEY.exec(key);
  return m ? `/api/cosmetics/animations/${m[1]}` : null;
}

/**
 * Plays an SVGA 2.x movie on a canvas with the `svga` player (decoding off
 * the main thread). `once` plays one pass then calls onDone; `loop` repeats.
 * Reduced motion shows the first frame only. The canvas keeps the movie's
 * aspect ratio inside the box the caller gives it.
 */
export function SvgaMovie({
  asset,
  mode = "once",
  className,
  onDone,
  onReady,
}: {
  asset: string;
  mode?: "once" | "loop";
  className?: string;
  onDone?: () => void;
  onReady?: (size: { width: number; height: number }) => void;
}) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const reduced = useReducedMotion();
  const done = useRef(onDone);
  const ready = useRef(onReady);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    done.current = onDone;
    ready.current = onReady;
  });

  useEffect(() => {
    const el = canvas.current;
    const url = svgaUrl(asset);
    if (!el || !url) return;
    let alive = true;
    let player: import("svga").Player | null = null;
    let parser: import("svga").Parser | null = null;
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
        if (reduced) {
          player.setConfig({ startFrame: 0, endFrame: 1, loop: 1 });
          window.setTimeout(() => done.current?.(), 1500);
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
      player?.destroy();
      parser?.destroy();
    };
  }, [asset, mode, reduced]);

  if (failed) return null;
  return <canvas ref={canvas} className={className} data-testid="svga-movie" aria-hidden />;
}
