"use client";

import { useEffect, useState } from "react";
import { motion, useReducedMotion } from "motion/react";

import { UserAvatar } from "@/components/common/user-avatar";
import { Sprite, useSheet } from "@/components/cosmetics/sprite";
import { pivotTranslate, pixelScale, revealDelays, rotateCss, totalMs } from "@/lib/cosmetics/sprite-math";
import type { RenderSpec } from "@/lib/cosmetics/types";

/**
 * Premium entrance (GL-ADR-036): a bounded screen shake and a full-screen
 * intro for LEGENDARY entrance effects. Never blocks input (pointer-events
 * none), no flashing (photosensitivity: one slow fade, no strobe), shake is
 * skipped for reduced motion or when the viewer turned it off.
 */

const SHAKE: Record<string, { px: number; ms: number }> = {
  soft: { px: 4, ms: 450 },
  strong: { px: 9, ms: 700 },
};

/** Shake the page once, decaying (Web Animations; reverts by itself). */
export function shakeScreen(level: string | undefined, allowed: boolean) {
  const s = level ? SHAKE[level] : undefined;
  if (!s || !allowed || typeof document === "undefined") return;
  if (window.matchMedia?.("(prefers-reduced-motion: reduce)").matches) return;
  const steps = 9;
  const frames: Keyframe[] = [];
  for (let i = 0; i <= steps; i++) {
    const decay = 1 - i / steps;
    const x = i === steps ? 0 : (i % 2 ? -1 : 1) * s.px * decay;
    const y = i === steps ? 0 : (i % 3 === 0 ? 1 : -1) * s.px * 0.5 * decay;
    frames.push({ transform: `translate(${x.toFixed(1)}px, ${y.toFixed(1)}px)` });
  }
  document.body.animate(frames, { duration: s.ms, easing: "ease-out" });
}

/** Hook: shake once when a premium effect starts. */
export function useShakeOnce(render: RenderSpec, allowed: boolean, delayMs = 0) {
  useEffect(() => {
    if (!render.shake) return;
    const id = window.setTimeout(() => shakeScreen(render.shake, allowed), delayMs);
    return () => window.clearTimeout(id);
    // Once per mount: the trigger never changes for a mounted effect.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
}

export const CINEMATIC_MS = 3400;

/** Full-screen intro: theme-coloured light, the burst, and the name card. */
export function Cinematic({
  render,
  name,
  avatarSeed,
  line,
  allowShake,
  onDone,
}: {
  render: RenderSpec;
  name: string;
  avatarSeed?: string | null;
  /** "just arrived" / "joined voice · #lounge" */
  line: string;
  allowShake: boolean;
  onDone: () => void;
}) {
  const reduced = useReducedMotion();
  const sheet = useSheet(render.asset);
  const [a, b] = render.colors?.length ? render.colors : ["#818cf8", "#22d3ee"];
  const order = revealDelays(render.reveal, sheet ? totalMs(sheet) : 1000, render.reveal_ms);
  const [fxOn, setFxOn] = useState(order.effect === 0);
  useEffect(() => {
    if (order.effect === 0) return;
    const id = window.setTimeout(() => setFxOn(true), order.effect);
    return () => window.clearTimeout(id);
  }, [order.effect]);
  useShakeOnce(render, allowShake, 260);
  useEffect(() => {
    const id = window.setTimeout(onDone, CINEMATIC_MS);
    return () => window.clearTimeout(id);
  }, [onDone]);

  return (
    <motion.div
      role="status"
      aria-live="polite"
      className="pointer-events-none fixed inset-0 z-[80] grid place-items-center overflow-hidden"
      initial={{ opacity: 0 }}
      animate={{ opacity: [0, 1, 1, 0] }}
      transition={{ duration: CINEMATIC_MS / 1000, times: [0, 0.12, 0.8, 1], ease: "easeInOut" }}
    >
      {/* Dim the page with the theme colours, darker at the edges. */}
      <div
        className="absolute inset-0"
        style={{
          background: `radial-gradient(60% 55% at 50% 48%, color-mix(in oklab, ${a} 32%, transparent), color-mix(in oklab, ${b ?? a} 14%, rgba(5,6,10,0.72)) 55%, rgba(5,6,10,0.86))`,
        }}
      />
      {/* Slow light rays (static for reduced motion). */}
      <motion.div
        aria-hidden
        className="absolute top-1/2 left-1/2 size-[160vmax] -translate-x-1/2 -translate-y-1/2 opacity-40 mix-blend-screen"
        style={{
          background: `repeating-conic-gradient(from 0deg, color-mix(in oklab, ${a} 55%, transparent) 0deg 6deg, transparent 6deg 22deg)`,
          maskImage: "radial-gradient(circle, black 0%, transparent 55%)",
          WebkitMaskImage: "radial-gradient(circle, black 0%, transparent 55%)",
        }}
        animate={reduced ? undefined : { rotate: 40 }}
        transition={{ duration: CINEMATIC_MS / 1000, ease: "linear" }}
      />
      <div className="relative flex flex-col items-center gap-5">
        <motion.div
          className="relative grid size-48 place-items-center"
          initial={reduced ? false : { scale: 0.85, opacity: 1 }}
          animate={{ scale: 1, opacity: 1 }}
          transition={{ type: "spring", stiffness: 160, damping: 14, delay: 0.15 }}
        >
          <motion.span
            className="relative grid place-items-center"
            initial={reduced ? false : { scale: 0.6, opacity: 0 }}
            animate={{ scale: 1, opacity: 1 }}
            transition={{ type: "spring", stiffness: 160, damping: 14, delay: 0.15 + order.avatar / 1000 }}
            data-testid="cinematic-avatar"
          >
            <span
              aria-hidden
              className="absolute -inset-6 rounded-full blur-3xl"
              style={{ background: `radial-gradient(circle, color-mix(in oklab, ${a} 60%, transparent), transparent 70%)` }}
            />
            <UserAvatar name={name} dicebearSeed={avatarSeed} size="xl" className="rounded-full ring-4 ring-white/20" />
          </motion.span>
          {sheet && fxOn ? (
            <span className="absolute top-1/2 left-1/2" style={{ transform: pivotTranslate(sheet, pixelScale(sheet, 320 * (render.scale ?? 1))) + rotateCss(render.rotate) }} aria-hidden>
              <Sprite asset={render.asset} mode={reduced ? "static" : "once"} scale={pixelScale(sheet, 320 * (render.scale ?? 1))} />
            </span>
          ) : null}
        </motion.div>
        <motion.div
          className="rounded-2xl px-6 py-3 text-center ring-1 ring-white/20 backdrop-blur-md"
          style={{ background: `linear-gradient(120deg, color-mix(in oklab, ${a} 40%, #0b0d10), color-mix(in oklab, ${b ?? a} 30%, #0b0d10))` }}
          initial={reduced ? false : { y: 24, opacity: 0, filter: "blur(6px)" }}
          animate={{ y: 0, opacity: 1, filter: "blur(0px)" }}
          transition={{ duration: 0.55, delay: 0.55 + order.avatar / 1000, ease: "easeOut" }}
        >
          <p className="font-display text-2xl font-bold tracking-tight text-white drop-shadow sm:text-3xl">{name}</p>
          <p className="mt-0.5 text-sm text-white/80">{line}</p>
        </motion.div>
      </div>
    </motion.div>
  );
}
