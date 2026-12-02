"use client";

import { useEffect, useRef, type CSSProperties } from "react";

import { Sprite, useSheet } from "@/components/cosmetics/sprite";
import { useMotionBudget } from "@/hooks/use-motion-budget";
import { pixelScale } from "@/lib/cosmetics/sprite-math";
import type { SceneLayer } from "@/lib/cosmetics/types";

/**
 * Scene layers (GL-ADR-037): whitelisted light / shape primitives and extra
 * sprites drawn inside a positioned host box. x/y are the layer centre as a
 * fraction of the box (outside 0..1 sits outside it); A→B motion animates the
 * position. Static when motion is off (reduced motion, a call, hidden tab).
 */

const ANIM_SECONDS: Record<string, number> = { pulse: 3, spin: 12, float: 4, flicker: 2.4, sweep: 3.2, twinkle: 2 };

function animation(l: SceneLayer, still: boolean): CSSProperties {
  const a = l.anim && l.anim !== "none" ? l.anim : null;
  if (!a || still || a === "twinkle") return {};
  const secs = (ANIM_SECONDS[a] ?? 3) / Math.max(0.1, l.speed || 1);
  return { animation: `glitch-fx-${a} ${secs.toFixed(2)}s ${a === "spin" || a === "sweep" ? "linear" : "ease-in-out"} infinite` };
}

const c = (l: SceneLayer, i: number, fallback: string) => l.colors?.[i] ?? l.colors?.[0] ?? fallback;

/** Deterministic pseudo-random in [0,1) (sparkle placement must not change between renders). */
function rand(seed: number): number {
  const x = Math.sin(seed * 12.9898 + 78.233) * 43758.5453;
  return x - Math.floor(x);
}

function SpriteLayer({ l, still }: { l: SceneLayer; still: boolean }) {
  const sheet = useSheet(l.asset);
  if (!sheet || !l.asset) return null;
  return <Sprite asset={l.asset} mode={still ? "static" : "loop"} scale={pixelScale(sheet, 120 * (l.scale || 1))} />;
}

function Visual({ l, still, idx }: { l: SceneLayer; still: boolean; idx?: number }) {
  const op = l.opacity ?? 1;
  const rot = l.rotate ?? 0;
  const base: CSSProperties = {
    position: "absolute",
    left: 0,
    top: 0,
    transform: `translate(-50%, -50%) rotate(${rot}deg)${l.flip ? " scaleX(-1)" : ""}`,
    opacity: op,
    mixBlendMode: (l.blend ?? (l.type === "vignette" || l.type === "gradient" ? "normal" : "screen")) as CSSProperties["mixBlendMode"],
    ["--fx-op" as string]: op,
    ["--fx-rot" as string]: `${rot}deg`,
    ...animation(l, still),
  };
  const w = `${(l.w ?? 0.6) * 100}cqw`;
  switch (l.type) {
    case "sprite":
      return (
        <span style={base} data-fx-anim data-fx-scene={idx}>
          <SpriteLayer l={l} still={still} />
        </span>
      );
    case "glow":
      return (
        <span
          data-fx-anim
          style={{
            ...base,
            width: w,
            height: l.h ? `${l.h * 100}cqh` : w,
            borderRadius: "9999px",
            background: `radial-gradient(closest-side, ${c(l, 0, "#fde68a")} 0%, color-mix(in oklab, ${c(l, 1, "#f59e0b")} 55%, transparent) ${35 + (l.softness ?? 0.5) * 25}%, transparent 100%)`,
            filter: `blur(${2 + (l.softness ?? 0.5) * 10}px)`,
          }}
        />
      );
    case "ring": {
      const t = 2 + (l.softness ?? 0.3) * 6;
      return (
        <span
          data-fx-anim
          style={{
            ...base,
            width: w,
            height: w,
            borderRadius: "9999px",
            border: `${t}px solid ${c(l, 0, "#fde68a")}`,
            boxShadow: `0 0 ${t * 3}px ${c(l, 1, "#f59e0b")}, inset 0 0 ${t * 3}px ${c(l, 1, "#f59e0b")}`,
          }}
        />
      );
    }
    case "rays": {
      const n = Math.max(3, Math.min(48, l.count || 14));
      const sector = 360 / n;
      return (
        <span
          data-fx-anim
          style={{
            ...base,
            width: w,
            height: w,
            borderRadius: "9999px",
            background: `repeating-conic-gradient(from 0deg, ${c(l, 0, "#fde68a")} 0deg ${(sector * 0.28).toFixed(2)}deg, transparent ${(sector * 0.28).toFixed(2)}deg ${sector.toFixed(2)}deg)`,
            maskImage: `radial-gradient(circle, black ${(l.softness ?? 0.4) * 30}%, transparent 70%)`,
            WebkitMaskImage: `radial-gradient(circle, black ${(l.softness ?? 0.4) * 30}%, transparent 70%)`,
          }}
        />
      );
    }
    case "beam":
      return (
        <span
          data-fx-anim
          style={{
            ...base,
            width: `${(l.w ?? 1.2) * 100}cqw`,
            height: `${(l.h ?? 0.18) * 100}cqh`,
            transform: `translate(-50%, -50%) rotate(${l.angle ?? rot}deg)`,
            ["--fx-rot" as string]: `${l.angle ?? rot}deg`,
            background: `linear-gradient(90deg, transparent, color-mix(in oklab, ${c(l, 0, "#ffffff")} 85%, transparent) 50%, transparent)`,
            filter: `blur(${1 + (l.softness ?? 0.4) * 8}px)`,
          }}
        />
      );
    case "sparkles": {
      const n = Math.max(1, Math.min(80, l.count || 24));
      const areaW = (l.w ?? 1) * 100;
      const areaH = (l.h ?? 1) * 100;
      return (
        <span style={{ ...base, width: `${areaW}cqw`, height: `${areaH}cqh`, animation: undefined }}>
          {Array.from({ length: n }, (_, i) => {
            const size = 2 + rand(i + 1) * 4;
            const dur = (1.4 + rand(i + 7) * 2.4) / Math.max(0.1, l.speed || 1);
            return (
              <span
                key={i}
                data-fx-anim
                style={{
                  position: "absolute",
                  left: `${rand(i + 3) * 100}%`,
                  top: `${rand(i + 5) * 100}%`,
                  width: size,
                  height: size,
                  borderRadius: "9999px",
                  background: c(l, i % 2, "#ffffff"),
                  boxShadow: `0 0 ${size * 2}px ${c(l, 0, "#fde68a")}`,
                  transform: "translate(-50%, -50%)",
                  animation: still ? undefined : `glitch-fx-twinkle ${dur.toFixed(2)}s ease-in-out ${(-rand(i + 11) * dur).toFixed(2)}s infinite`,
                }}
              />
            );
          })}
        </span>
      );
    }
    case "gradient":
      return (
        <span
          data-fx-anim
          style={{
            ...base,
            left: "50%",
            top: "50%",
            width: "100cqw",
            height: "100cqh",
            transform: "translate(-50%, -50%)",
            background: `linear-gradient(${l.angle ?? 135}deg, ${(l.colors?.length ? l.colors : ["#f97316", "#7c3aed"]).join(", ")})`,
          }}
        />
      );
    case "vignette":
      return (
        <span
          style={{
            ...base,
            left: "50%",
            top: "50%",
            width: "100cqw",
            height: "100cqh",
            transform: "translate(-50%, -50%)",
            background: `radial-gradient(ellipse at ${l.x * 100}% ${l.y * 100}%, transparent ${25 + (l.softness ?? 0.5) * 40}%, ${c(l, 0, "#000000")} 100%)`,
            animation: undefined,
          }}
        />
      );
    default:
      return null;
  }
}

/** Position wrapper: the layer centre, animated from A to B when it has a motion. */
function Placed({ l, still, children }: { l: SceneLayer; still: boolean; children: React.ReactNode }) {
  const ref = useRef<HTMLSpanElement | null>(null);
  const m = l.motion;
  const fill = l.type === "gradient" || l.type === "vignette";
  useEffect(() => {
    const el = ref.current;
    if (!el || !m || still || fill) return;
    const a = { left: `${m.from[0] * 100}%`, top: `${m.from[1] * 100}%` };
    const b = { left: `${m.to[0] * 100}%`, top: `${m.to[1] * 100}%` };
    const anim = el.animate([a, b], {
      duration: m.duration_ms,
      delay: m.delay_ms ?? 0,
      easing: m.easing ?? "ease-in-out",
      iterations: m.repeat === "once" ? 1 : Infinity,
      direction: m.repeat === "pingpong" ? "alternate" : "normal",
      fill: "both",
    });
    return () => anim.cancel();
  }, [m, still, fill]);
  const at = m && !fill ? m.from : [l.x, l.y];
  return (
    <span
      ref={ref}
      className={fill ? "pointer-events-none absolute inset-0" : "pointer-events-none absolute"}
      style={fill ? undefined : { left: `${at[0] * 100}%`, top: `${at[1] * 100}%` }}
      aria-hidden
    >
      {children}
    </span>
  );
}

/**
 * Draws the scene layers of one depth ("back" behind the surface content,
 * "front" over it) inside the nearest positioned ancestor. The host box is a
 * size container so cqw/cqh units follow it.
 */
export function SceneLayers({ layers, z = "front", className }: { layers?: SceneLayer[]; z?: "front" | "back"; className?: string }) {
  const budget = useMotionBudget();
  const still = budget === "minimal";
  const list = (layers ?? []).filter((l) => (l.z ?? "front") === z);
  if (list.length === 0) return null;
  return (
    <span
      className={className ?? "pointer-events-none absolute inset-0"}
      style={{ containerType: "size", zIndex: z === "back" ? 0 : 20 }}
      aria-hidden
    >
      {list.map((l, i) => (
        <Placed key={i} l={l} still={still}>
          <Visual l={l} still={still} idx={layers!.indexOf(l)} />
        </Placed>
      ))}
    </span>
  );
}
