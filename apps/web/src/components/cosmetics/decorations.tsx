"use client";

import { useState, type CSSProperties, type ReactNode } from "react";

import { SceneLayers } from "@/components/cosmetics/scene";
import { Sprite, useSheet, type SpriteMode } from "@/components/cosmetics/sprite";
import { useLoadout } from "@/hooks/cosmetics/use-cosmetics";
import { anchorTranslate, pixelScale, placement, rotateCss } from "@/lib/cosmetics/sprite-math";
import type { Equipped, Loadout, RenderSpec } from "@/lib/cosmetics/types";
import { cn } from "@/lib/utils";

export type Animate = "always" | "hover" | "never";

/** One sprite centred on its parent box, sized to about `target` CSS px. */
function Centered({ spec, target, mode, z, lift = 0 }: { spec: RenderSpec; target: number; mode: SpriteMode; z: number; lift?: number }) {
  const sheet = useSheet(spec.asset || undefined);
  if (!sheet || !spec.asset) return null;
  const scale = pixelScale(sheet, target * (spec.scale ?? 1));
  // Designer placement (GL-ADR-035): anchor + offset as a fraction of the avatar box.
  const at = placement(spec.anchor, spec.offset);
  return (
    <span
      className="pointer-events-none absolute"
      style={{ zIndex: z, left: `${at.left}%`, top: `${at.top}%`, transform: `${anchorTranslate(spec.anchor)} translateY(-${lift}px)${rotateCss(spec.rotate)}` }}
      data-fx-asset={spec.asset}
      aria-hidden
    >
      <Sprite asset={spec.asset} mode={mode} scale={scale} opacity={spec.opacity} />
    </span>
  );
}

function slot(l: Loadout | null | undefined, key: keyof Loadout["slots"]): Equipped | undefined {
  return l?.slots?.[key];
}

/**
 * An avatar with its owner's avatar frame and aura, both drawn in front of the
 * avatar (the art is transparent in the middle, so the face stays visible). Pass
 * `loadout` to preview a look that is not saved yet.
 */
export function DecoratedAvatar({
  userId,
  loadout,
  size,
  animate = "always",
  children,
  className,
}: {
  userId?: string | null;
  loadout?: Loadout | null;
  /** Avatar size in CSS px (sm 32, md 40, lg 56, xl 80). */
  size: number;
  animate?: Animate;
  children: ReactNode;
  className?: string;
}) {
  const fetched = useLoadout(loadout === undefined ? userId : null);
  const l = loadout === undefined ? fetched : loadout;
  const [hover, setHover] = useState(false);
  const frame = slot(l, "avatar.frame");
  const aura = slot(l, "avatar.aura");
  if (!frame && !aura) return <>{children}</>;
  const mode: SpriteMode = animate === "always" || (animate === "hover" && hover) ? "loop" : "static";
  return (
    <span
      className={cn("relative inline-flex shrink-0", className)}
      onMouseEnter={animate === "hover" ? () => setHover(true) : undefined}
      onMouseLeave={animate === "hover" ? () => setHover(false) : undefined}
    >
      {/* Scene layers (GL-ADR-037) may sit behind the avatar or spill around it. */}
      <SceneLayers layers={[...(frame?.render.scene ?? []), ...(aura?.render.scene ?? [])]} z="back" />
      <span className="relative z-[1] inline-flex">{children}</span>
      {frame ? <Centered spec={frame.render} target={size * 1.7} mode={mode} z={2} /> : null}
      {aura ? <Centered spec={aura.render} target={size * 1.35} mode={mode} z={3} lift={size * 0.12} /> : null}
      <SceneLayers layers={[...(frame?.render.scene ?? []), ...(aura?.render.scene ?? [])]} z="front" />
    </span>
  );
}

function gradient(colors: string[] | undefined, alpha: number): string {
  const [a, b] = colors?.length ? colors : ["#818cf8", "#22d3ee"];
  const mix = (c: string, p: number) => `color-mix(in oklab, ${c} ${Math.round(p * 100)}%, transparent)`;
  return `linear-gradient(90deg, ${mix(a, alpha)}, ${mix(b ?? a, alpha * 0.55)} 55%, transparent)`;
}

/**
 * Nameplate: a themed band with the item's ambient sprite tiled behind the
 * name. The name and role text stay on top, unchanged and readable.
 */
export function Nameplate({
  userId,
  loadout,
  animate = "always",
  children,
  className,
}: {
  userId?: string | null;
  loadout?: Loadout | null;
  animate?: Animate;
  children: ReactNode;
  className?: string;
}) {
  const fetched = useLoadout(loadout === undefined ? userId : null);
  const l = loadout === undefined ? fetched : loadout;
  const plate = slot(l, "nameplate.base");
  const [hover, setHover] = useState(false);
  if (!plate) return <div className={className}>{children}</div>;
  const mode: SpriteMode = animate === "always" || (animate === "hover" && hover) ? "loop" : "static";
  return (
    <div
      className={cn("relative isolate overflow-hidden rounded-lg", className)}
      onMouseEnter={() => setHover(true)}
      onMouseLeave={() => setHover(false)}
    >
      <span className="pointer-events-none absolute inset-0 -z-10" style={{ background: gradient(plate.render.colors, 0.42) }} aria-hidden />
      {plate.render.asset ? (
        <span
          className="pointer-events-none absolute inset-0 -z-10 opacity-60"
          style={{ maskImage: "linear-gradient(90deg, black 30%, transparent)", WebkitMaskImage: "linear-gradient(90deg, black 30%, transparent)" }}
          aria-hidden
        >
          <Sprite asset={plate.render.asset} mode={mode} tile scale={1} />
        </span>
      ) : null}
      <SceneLayers layers={plate.render.scene} z="back" className="pointer-events-none absolute inset-0 -z-10" />
      <span className="relative">{children}</span>
      <SceneLayers layers={plate.render.scene} z="front" />
    </div>
  );
}

/** Profile frame (gradient border + corner sprites) and profile effect (inside the card). */
export function ProfileDecor({
  userId,
  loadout,
  children,
  className,
  play = true,
  loop = false,
}: {
  userId?: string | null;
  loadout?: Loadout | null;
  children: ReactNode;
  className?: string;
  play?: boolean;
  /** Keep one-shot profile effects looping (editors, so placement stays visible). */
  loop?: boolean;
}) {
  const fetched = useLoadout(loadout === undefined ? userId : null);
  const l = loadout === undefined ? fetched : loadout;
  const frame = slot(l, "profile.frame");
  const effect = slot(l, "profile.effect");
  const effectSheet = useSheet(effect?.render.asset || undefined);
  const frameSheet = useSheet(frame?.render.asset || undefined);
  const [effectDone, setEffectDone] = useState(false);
  const colors = frame?.render.colors ?? effect?.render.colors;
  const border: CSSProperties | undefined = frame
    ? { background: `linear-gradient(140deg, ${colors?.[0] ?? "#818cf8"}, ${colors?.[1] ?? colors?.[0] ?? "#22d3ee"})` }
    : undefined;
  const tile = Boolean(effectSheet && effectSheet.loop && effectSheet.w >= 120);
  const effectScene = play ? effect?.render.scene : undefined;
  return (
    <div className={cn("relative isolate", frame && "rounded-[14px] p-[2px]", className)} style={border}>
      {/* Frame scene (GL-ADR-037): around and outside the card, behind or over it. */}
      <SceneLayers layers={frame?.render.scene} z="back" />
      <div className="relative overflow-hidden rounded-xl bg-glitch-surface">
        <SceneLayers layers={effectScene} z="back" />
        {effectScene?.some((x) => (x.z ?? "front") === "back") ? <div className="relative z-[1]">{children}</div> : children}
        <SceneLayers layers={effectScene} z="front" />
        {effect && effect.render.asset && effectSheet && play && !effectDone ? (
          <span className="pointer-events-none absolute inset-0 z-10 mix-blend-screen" aria-hidden>
            {tile ? (
              <Sprite asset={effect.render.asset} tile scale={2} opacity={0.8} />
            ) : (
              <span
                className="absolute"
                style={(() => {
                  const anchor = effect.render.anchor ?? "bottom";
                  const at = placement(anchor, effect.render.offset);
                  return { left: `${at.left}%`, top: `${at.top}%`, transform: anchorTranslate(anchor) + rotateCss(effect.render.rotate) };
                })()}
                data-fx-asset={effect.render.asset}
              >
                <Sprite
                  asset={effect.render.asset}
                  mode={effectSheet.loop || loop ? "loop" : "once"}
                  scale={pixelScale(effectSheet, 220 * (effect.render.scale ?? 1))}
                  opacity={0.85}
                  onDone={effectSheet.loop || loop ? undefined : () => setEffectDone(true)}
                />
              </span>
            )}
          </span>
        ) : null}
      </div>
      <SceneLayers layers={frame?.render.scene} z="front" className="pointer-events-none absolute inset-0 z-30" />
      {frame && frame.render.asset && frameSheet ? (
        <>
          <span className="pointer-events-none absolute -top-3 -left-3 z-20" aria-hidden>
            <Sprite asset={frame.render.asset} scale={pixelScale(frameSheet, 44)} />
          </span>
          <span className="pointer-events-none absolute -top-3 -right-3 z-20 -scale-x-100" aria-hidden>
            <Sprite asset={frame.render.asset} scale={pixelScale(frameSheet, 44)} />
          </span>
        </>
      ) : null}
    </div>
  );
}

/**
 * A message wrapped in its author's nameplate: the same themed band and
 * ambient sprite as the member list, behind the name and the text. Authors
 * without a nameplate get the plain message.
 */
/** The equipped nameplate of a user (undefined when none). */
export function useNameplate(userId?: string | null): Equipped | undefined {
  return slot(useLoadout(userId), "nameplate.base");
}

/**
 * Chat nameplate: a banner that frames the author's avatar and name (never
 * the message body, which stays plain below it). Theme colours paint the
 * banner; the nameplate's animation lives on the right edge and fades
 * towards the name so the text stays readable.
 */
export function NameplateBanner({ plate, className, children }: { plate: Equipped; className?: string; children: ReactNode }) {
  const [a, b] = plate.render.colors?.length ? plate.render.colors : ["#818cf8", "#22d3ee"];
  return (
    <div
      className={cn("relative isolate flex w-[min(100%,26rem)] min-w-0 items-center gap-2 overflow-hidden rounded-xl py-1 pr-4 pl-1 ring-1", className)}
      style={{
        background: `linear-gradient(100deg, color-mix(in oklab, ${a} 55%, #0b0d10), color-mix(in oklab, ${b ?? a} 42%, #0b0d10))`,
        ["--tw-ring-color" as string]: `color-mix(in oklab, ${a} 45%, transparent)`,
      }}
      data-testid="nameplate-banner"
    >
      {plate.render.asset ? (
        <span
          className="pointer-events-none absolute inset-y-0 right-0 -z-10 w-[55%] opacity-85"
          style={{ maskImage: "linear-gradient(270deg, black 45%, transparent)", WebkitMaskImage: "linear-gradient(270deg, black 45%, transparent)" }}
          aria-hidden
        >
          <Sprite asset={plate.render.asset} mode="loop" tile scale={1} />
        </span>
      ) : null}
      {/* Scene layers stay under the avatar and name and fade out on the left, so the name stays readable. */}
      <span
        className="pointer-events-none absolute inset-0 -z-10"
        style={{ maskImage: "linear-gradient(90deg, transparent 15%, black 55%)", WebkitMaskImage: "linear-gradient(90deg, transparent 15%, black 55%)" }}
        aria-hidden
      >
        <SceneLayers layers={plate.render.scene} z="back" />
        <SceneLayers layers={plate.render.scene} z="front" />
      </span>
      {children}
    </div>
  );
}

export function MessagePlate({
  userId,
  className,
  children,
}: {
  userId?: string | null;
  className?: string;
  children: ReactNode;
}) {
  const l = useLoadout(userId);
  const plate = slot(l, "nameplate.base");
  if (!plate) return <>{children}</>;
  const [a, b] = plate.render.colors?.length ? plate.render.colors : ["#818cf8", "#22d3ee"];
  return (
    <div
      className={cn("relative isolate w-fit max-w-full overflow-hidden rounded-xl px-3 py-1.5 ring-1", className)}
      style={{
        background: `linear-gradient(100deg, color-mix(in oklab, ${a} 22%, transparent), color-mix(in oklab, ${b ?? a} 10%, transparent) 70%)`,
        ["--tw-ring-color" as string]: `color-mix(in oklab, ${a} 35%, transparent)`,
      }}
    >
      {plate.render.asset ? (
        <span
          className="pointer-events-none absolute inset-0 -z-10 opacity-45"
          style={{ maskImage: "linear-gradient(90deg, black, transparent 85%)", WebkitMaskImage: "linear-gradient(90deg, black, transparent 85%)" }}
          aria-hidden
        >
          <Sprite asset={plate.render.asset} mode="loop" tile scale={1} />
        </span>
      ) : null}
      <SceneLayers layers={plate.render.scene} z="back" className="pointer-events-none absolute inset-0 -z-10" />
      <span className="relative">{children}</span>
    </div>
  );
}
