/**
 * An avatar with its owner's avatar frame and aura drawn in front (the art is
 * transparent in the middle), as one still frame of the sprite: the same
 * frame the web shows when motion is off. Sizes and placement follow the web
 * (components/cosmetics/decorations.tsx): frame about 1.7x the avatar, aura
 * about 1.35x and lifted a little.
 */
import type { RenderSpec } from "@glitch/client/cosmetics/types";
import { pixelScale, placement, type Anchor } from "@glitch/client/cosmetics/sprite-math";
import { Image } from "expo-image";
import { memo, type ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import { useLoadout, useSheet } from "@/lib/cosmetics";
import { frameOrigin, sheetSize, tint } from "@/lib/sprite-frame";

function anchorShift(anchor: Anchor | undefined, w: number, h: number): { dx: number; dy: number } {
  switch (anchor) {
    case "top":
      return { dx: -w / 2, dy: 0 };
    case "bottom":
      return { dx: -w / 2, dy: -h };
    case "left":
      return { dx: 0, dy: -h / 2 };
    case "right":
      return { dx: -w, dy: -h / 2 };
    default:
      return { dx: -w / 2, dy: -h / 2 };
  }
}

const StillSprite = memo(function StillSprite({ spec, box, target, lift = 0 }: { spec: RenderSpec; box: number; target: number; lift?: number }) {
  const loaded = useSheet(spec.asset || undefined);
  if (!loaded) return null;
  const { sheet, png, frame, headers } = loaded;
  const scale = pixelScale(sheet, target * (spec.scale ?? 1));
  const w = sheet.w * scale;
  const h = sheet.h * scale;
  const full = sheetSize(sheet);
  const o = frameOrigin(sheet, frame);
  const at = placement(spec.anchor, spec.offset);
  const shift = anchorShift(spec.anchor, w, h);
  return (
    <View
      pointerEvents="none"
      style={{
        position: "absolute",
        left: (at.left / 100) * box + shift.dx,
        top: (at.top / 100) * box + shift.dy - lift,
        width: w,
        height: h,
        overflow: "hidden",
        opacity: spec.opacity ?? 1,
        transform: spec.rotate ? [{ rotate: `${spec.rotate}deg` }] : undefined,
      }}
    >
      <Image
        source={{ uri: png, headers }}
        style={{ position: "absolute", left: -o.x * scale, top: -o.y * scale, width: full.width * scale, height: full.height * scale }}
        contentFit="fill"
        cachePolicy="memory-disk"
        recyclingKey={spec.asset}
      />
    </View>
  );
});

export const DecoratedAvatar = memo(function DecoratedAvatar({
  userId,
  size,
  children,
}: {
  userId: string | null | undefined;
  size: number;
  children: ReactNode;
}) {
  const l = useLoadout(userId);
  const frame = l?.slots["avatar.frame"];
  const aura = l?.slots["avatar.aura"];
  if (!frame && !aura) return <>{children}</>;
  return (
    <View style={[styles.box, { width: size, height: size }]}>
      {children}
      {frame ? <StillSprite spec={frame.render} box={size} target={size * 1.7} /> : null}
      {aura ? <StillSprite spec={aura.render} box={size} target={size * 1.35} lift={size * 0.12} /> : null}
    </View>
  );
});

const styles = StyleSheet.create({
  box: { overflow: "visible" },
  tag: { borderRadius: 6, paddingHorizontal: 6, paddingVertical: 1, flexShrink: 1 },
});

/** The owner's nameplate colour behind their name (static band, no sprite). */
export const NameTag = memo(function NameTag({ userId, children }: { userId: string | null | undefined; children: ReactNode }) {
  const l = useLoadout(userId);
  const bg = tint(l?.slots["nameplate.base"]?.render.colors?.[0], 0.35);
  if (!bg) return <>{children}</>;
  return <View style={[styles.tag, { backgroundColor: bg }]}>{children}</View>;
});
