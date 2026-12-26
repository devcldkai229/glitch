"use client";

import { useEffect, useRef } from "react";

import { BANDS, subscribeLevel } from "@/lib/voice/audio-levels";
import { cn } from "@/lib/utils";

/**
 * Live sound-wave bars for one person (Discord-style "is talking" cue).
 * Bars are driven by the audio-levels loop through direct style writes:
 * no React render per frame. Flat and dim when silent; respects reduced
 * motion by showing a static "speaking" state instead of moving bars.
 */
export function VoiceWave({ userId, size = "sm", className }: { userId: string; size?: "sm" | "md"; className?: string }) {
  const bars = useRef<(HTMLSpanElement | null)[]>([]);
  const box = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    const reduced = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false;
    return subscribeLevel(userId, (bands, level) => {
      const active = level > 0;
      box.current?.toggleAttribute("data-active", active);
      bands.forEach((v, i) => {
        const el = bars.current[i];
        if (!el) return;
        const h = reduced ? (active ? 0.7 : 0.2) : active ? Math.max(0.3, v) : 0.2;
        el.style.transform = `scaleY(${h.toFixed(3)})`;
      });
    });
  }, [userId]);
  const height = size === "md" ? "h-4" : "h-3";
  return (
    <span
      ref={box}
      aria-hidden
      className={cn(
        // Collapsed while silent (no empty gap next to the name), expands when talking.
        "group/wave inline-flex max-w-0 shrink-0 items-center gap-[2px] overflow-hidden opacity-0 transition-[max-width,opacity] duration-150 data-[active]:max-w-6 data-[active]:opacity-100",
        height,
        className,
      )}
    >
      {Array.from({ length: BANDS }, (_, i) => (
        <span
          key={i}
          ref={(el) => {
            bars.current[i] = el;
          }}
          className={cn(
            "block h-full origin-center rounded-full bg-glitch-success transition-transform duration-75 ease-out",
            size === "md" ? "w-[3px]" : "w-[2px]",
          )}
          style={{ transform: "scaleY(0.2)" }}
        />
      ))}
    </span>
  );
}
