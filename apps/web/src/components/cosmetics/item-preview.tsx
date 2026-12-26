"use client";

import { UserAvatar } from "@/components/common/user-avatar";
import { DecoratedAvatar, Nameplate, ProfileDecor, type Animate } from "@/components/cosmetics/decorations";
import { Sprite, useSheet } from "@/components/cosmetics/sprite";
import { anchorTranslate, pivotTranslate, pixelScale, placement, rotateCss } from "@/lib/cosmetics/sprite-math";
import type { CatalogItem, Loadout, RenderSpec, SlotKey } from "@/lib/cosmetics/types";

export type Me = { id: string; name: string; seed: string | null };

/** A loadout holding just this item (for previews), on top of `base` when given. */
export function previewLoadout(item: CatalogItem, base?: Loadout | null): Loadout {
  const slot = item.slots[0] as SlotKey;
  return {
    user_id: base?.user_id ?? "preview",
    version: base?.version ?? 0,
    slots: { ...(base?.slots ?? {}), [slot]: { item: item.slug, kind: item.kind, revision: item.revision, render: item.render } },
  };
}

function Burst({ spec, playing, target, pivot = false }: { spec: RenderSpec; playing: boolean; target: number; pivot?: boolean }) {
  const sheet = useSheet(spec.asset);
  if (!sheet) return null;
  const at = placement(spec.anchor, spec.offset);
  const scale = pixelScale(sheet, target * (spec.scale ?? 1));
  return (
    <span
      className="pointer-events-none absolute z-20"
      // Entrances land their impact point on the avatar, as they play for real.
      style={{ left: `${at.left}%`, top: `${at.top}%`, transform: (pivot ? pivotTranslate(sheet, scale) : anchorTranslate(spec.anchor)) + rotateCss(spec.rotate) }}
      aria-hidden
    >
      <Sprite asset={spec.asset} mode={playing ? "loop" : "static"} scale={scale} opacity={spec.opacity} />
    </span>
  );
}

/** Artwork-first preview of one item on the viewer's own avatar and name. */
export function ItemPreview({ item, me, playing, compact = false }: { item: CatalogItem; me: Me; playing: boolean; compact?: boolean }) {
  const l = previewLoadout(item);
  const animate: Animate = playing ? "always" : "never";
  const slot = item.slots[0];
  const avatar = (size: "md" | "lg" | "xl") => <UserAvatar name={me.name} dicebearSeed={me.seed} size={size} />;
  switch (slot) {
    case "avatar.frame":
    case "avatar.aura":
      return (
        <div className="grid h-full place-items-center">
          <DecoratedAvatar loadout={l} size={compact ? 56 : 80} animate={animate}>
            {avatar(compact ? "lg" : "xl")}
          </DecoratedAvatar>
        </div>
      );
    case "nameplate.base":
      return (
        <div className="grid h-full place-items-center px-3">
          <Nameplate loadout={l} animate={animate} className="flex w-full max-w-56 items-center gap-2.5 px-2.5 py-2">
            {avatar("md")}
            <span className="min-w-0">
              <span className="block truncate text-sm font-semibold text-glitch-text">{me.name}</span>
              <span className="block text-[11px] text-glitch-muted">online</span>
            </span>
          </Nameplate>
        </div>
      );
    case "profile.frame":
    case "profile.effect":
      return (
        <div className="grid h-full place-items-center p-3">
          <ProfileDecor loadout={l} play={playing} className="w-full max-w-48">
            <div className="h-10 bg-linear-to-br from-glitch-accent/30 via-glitch-surface-2 to-glitch-surface" />
            <div className="-mt-5 px-3 pb-3">
              {avatar("lg")}
              <p className="mt-1 truncate text-sm font-semibold text-glitch-text">{me.name}</p>
            </div>
          </ProfileDecor>
        </div>
      );
    default:
      return (
        <div className="relative grid h-full place-items-center">
          {avatar(compact ? "lg" : "xl")}
          <Burst spec={item.render} playing={playing} target={compact ? 110 : 140} pivot={slot === "community.entrance"} />
        </div>
      );
  }
}
