"use client";

import { Gift as GiftIcon } from "lucide-react";

import { Sprite } from "@/components/cosmetics/sprite";
import { SvgaMovie, isAnimationKey } from "@/components/cosmetics/svga-movie";
import { isVideoKey, videoFileUrl } from "@/components/cosmetics/video-movie";
import type { GiftEffect } from "@/lib/live/flares";
import { cn } from "@/lib/utils";

/**
 * A gift's picture in the tray: a still frame, and the effect playing in the
 * same box while `playing` (hover / focus / selected). It never grows past
 * its box, so browsing the tray stays calm. It takes no pointer events: the
 * still/playing swap must never steal a click from the tile.
 */
export function GiftThumb({ effect, playing, className }: { effect?: GiftEffect; playing: boolean; className?: string }) {
  const asset = effect?.render.asset;
  return (
    <span className={cn("pointer-events-none relative grid size-14 place-items-center overflow-hidden", className)} aria-hidden>
      {!asset ? (
        <GiftIcon className="size-6 text-glitch-muted" />
      ) : isVideoKey(asset) ? (
        playing ? (
          <SvgaMovie asset={asset} mode="loop" className="max-h-full max-w-full" />
        ) : (
          // eslint-disable-next-line @next/next/no-img-element -- same-origin poster of a designer upload
          <img src={videoFileUrl(asset, "poster.png") ?? ""} alt="" className="max-h-full max-w-full object-contain" />
        )
      ) : isAnimationKey(asset) ? (
        <SvgaMovie key={playing ? "play" : "still"} asset={asset} mode="loop" still={!playing} className="max-h-full max-w-full" />
      ) : (
        <Sprite key={playing ? "play" : "still"} asset={asset} mode={playing ? "loop" : "static"} scale={1} className="max-h-full max-w-full" />
      )}
    </span>
  );
}
