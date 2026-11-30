"use client";

import { useEffect, useRef, type CSSProperties, type ReactNode } from "react";
import { useReducedMotion } from "motion/react";

import { SvgaMovie } from "@/components/cosmetics/svga-movie";
import type { GiftBanner, Rect } from "@/lib/cosmetics/types";
import { cn } from "@/lib/utils";

/** Default artwork (600x200 SVGA, no sound). */
export const DEFAULT_BANNER_ART = "/live/legendary-banner.svga";

/** Default layout: a slim banner at the top centre, the line in its middle. */
export const DEFAULT_BANNER: GiftBanner = { box: [0.08, 0.015, 0.84, 0.115], text: [0.15, 0.2, 0.7, 0.6], font: 1 };

export function bannerOf(spec?: GiftBanner | null): GiftBanner {
  return spec ?? DEFAULT_BANNER;
}

/** Absolute placement of a rect (fractions of the parent). */
export function rectStyle(r: Rect): CSSProperties {
  return { left: `${r[0] * 100}%`, top: `${r[1] * 100}%`, width: `${r[2] * 100}%`, height: `${r[3] * 100}%` };
}

/** The banner artwork, stretched to its box. */
export function BannerArt({ asset }: { asset?: string }) {
  return <SvgaMovie asset={asset || DEFAULT_BANNER_ART} mode="loop" stretch className="absolute inset-0" />;
}

/**
 * The running line inside the banner's text box: vertically centred, sized
 * from the box height and the designer's font scale; it enters on the right
 * and leaves on the left, again and again (static when motion is reduced).
 */
export function BannerLine({ spec, children, running = true, testId }: { spec: GiftBanner; children: ReactNode; running?: boolean; testId?: string }) {
  const reduced = useReducedMotion();
  const line = useRef<HTMLSpanElement>(null);
  const move = running && !reduced;
  useEffect(() => {
    const el = line.current;
    if (!move || !el || typeof el.animate !== "function") return;
    const run = el.animate([{ transform: "translateX(0)" }, { transform: "translateX(-100%)" }], { duration: 4500, iterations: Infinity, easing: "linear" });
    return () => run.cancel();
  }, [move, children]);
  return (
    <span className="absolute flex items-center overflow-hidden [container-type:size]" style={rectStyle(spec.text)} aria-hidden>
      <span
        ref={line}
        className={cn("block leading-none whitespace-nowrap text-white", move ? "pl-[100%]" : "mx-auto truncate")}
        style={{ fontSize: `calc(${spec.font || 1} * 62cqh)`, textShadow: "0 1px 2px rgba(0,0,0,.6)" }}
        data-testid={testId}
      >
        {children}
      </span>
    </span>
  );
}
