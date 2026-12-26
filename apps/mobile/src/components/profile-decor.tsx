/**
 * Profile cosmetics on a profile card, following the web ProfileDecor and
 * Nameplate (apps/web/src/components/cosmetics/decorations.tsx): the profile
 * frame is a gradient border with its sprite in both top corners, the profile
 * effect plays once inside the card (or loops when its sheet loops), and both
 * items' scene layers sit behind or over the card. The nameplate is a themed
 * gradient band behind the name with its own scene.
 */
import type { Equipped, Loadout } from "@glitch/client/cosmetics/types";
import { placement, type Anchor } from "@glitch/client/cosmetics/sprite-math";
import { memo, useState, type ReactNode } from "react";
import { StyleSheet, View, type LayoutChangeEvent } from "react-native";
import Svg, { Defs, LinearGradient, Rect, Stop } from "react-native-svg";
import { useLoadout, useSheet } from "@/lib/cosmetics";
import { colors as theme } from "@/theme";
import { SceneLayers } from "./scene-layers";
import { Sprite } from "./sprite";

function useBox(): [{ width: number; height: number }, (e: LayoutChangeEvent) => void] {
  const [box, setBox] = useState({ width: 0, height: 0 });
  const onLayout = (e: LayoutChangeEvent) => {
    const { width, height } = e.nativeEvent.layout;
    setBox((b) => (Math.abs(b.width - width) < 1 && Math.abs(b.height - height) < 1 ? b : { width, height }));
  };
  return [box, onLayout];
}

function Band({ colors, id, opacities, angle = 140, radius }: { colors: string[]; id: string; opacities: [number, number, number?]; angle?: number; radius: number }) {
  const a = (angle * Math.PI) / 180;
  const [c0, c1] = [colors[0] ?? "#818cf8", colors[1] ?? colors[0] ?? "#22d3ee"];
  return (
    <Svg style={StyleSheet.absoluteFill} pointerEvents="none">
      <Defs>
        <LinearGradient id={id} x1={0.5 - Math.sin(a) / 2} y1={0.5 + Math.cos(a) / 2} x2={0.5 + Math.sin(a) / 2} y2={0.5 - Math.cos(a) / 2}>
          {[
            <Stop key="a" offset="0" stopColor={c0} stopOpacity={opacities[0]} />,
            <Stop key="b" offset={opacities[2] === undefined ? "1" : "0.55"} stopColor={c1} stopOpacity={opacities[1]} />,
            ...(opacities[2] === undefined ? [] : [<Stop key="c" offset="1" stopColor={c1} stopOpacity={opacities[2]} />]),
          ]}
        </LinearGradient>
      </Defs>
      <Rect width="100%" height="100%" rx={radius} fill={`url(#${id})`} />
    </Svg>
  );
}

/** The web's anchorTranslate as percentages of the sprite's own size. */
function anchorPct(anchor: Anchor): [number, number] {
  switch (anchor) {
    case "top":
      return [-50, 0];
    case "bottom":
      return [-50, -100];
    case "left":
      return [0, -50];
    case "right":
      return [-100, -50];
    default:
      return [-50, -50];
  }
}

/** The profile effect inside the card: once, or looping when its sheet loops. */
function Effect({ effect }: { effect: Equipped }) {
  const sheet = useSheet(effect.render.asset || undefined);
  const [done, setDone] = useState(false);
  if (!sheet || !effect.render.asset || done) return null;
  const anchor = effect.render.anchor ?? "bottom";
  const at = placement(anchor, effect.render.offset);
  const [sx, sy] = anchorPct(anchor);
  return (
    <View pointerEvents="none" style={[StyleSheet.absoluteFill, { zIndex: 10, mixBlendMode: "screen" }]}>
      <View
        style={{
          position: "absolute",
          left: `${at.left}%`,
          top: `${at.top}%`,
          transform: [
            { translateX: `${sx}%` },
            { translateY: `${sy}%` },
            ...(effect.render.rotate ? [{ rotate: `${effect.render.rotate}deg` }] : []),
          ],
        }}
      >
        <Sprite
          asset={effect.render.asset}
          target={220 * (effect.render.scale ?? 1)}
          mode={sheet.sheet.loop ? "loop" : "once"}
          opacity={0.85}
          onDone={sheet.sheet.loop ? undefined : () => setDone(true)}
        />
      </View>
    </View>
  );
}

export const ProfileDecor = memo(function ProfileDecor({
  userId,
  loadout,
  play = true,
  children,
}: {
  userId: string | null | undefined;
  /** A look to preview instead of the saved one (shop, Studio). */
  loadout?: Loadout | null;
  /** False while the screen is not in front (no effect, still scenes). */
  play?: boolean;
  children: ReactNode;
}) {
  const fetched = useLoadout(loadout === undefined ? userId : null);
  const l = loadout === undefined ? fetched : loadout;
  const [box, onLayout] = useBox();
  const frame = l?.slots["profile.frame"];
  const effect = l?.slots["profile.effect"];
  if (!frame && !effect) return <>{children}</>;
  const colors = frame?.render.colors ?? effect?.render.colors ?? [];
  return (
    <View onLayout={onLayout} style={[styles.outer, frame ? styles.framed : null]}>
      {frame ? <Band colors={colors} id={`pf-${userId}`} opacities={[1, 1]} radius={14} /> : null}
      <SceneLayers layers={frame?.render.scene} z="back" width={box.width} height={box.height} still={!play} />
      <View style={styles.card}>
        <SceneLayers layers={play ? effect?.render.scene : undefined} z="back" width={box.width} height={box.height} />
        {children}
        <SceneLayers layers={play ? effect?.render.scene : undefined} z="front" width={box.width} height={box.height} />
        {effect && play ? <Effect effect={effect} /> : null}
      </View>
      <SceneLayers layers={frame?.render.scene} z="front" width={box.width} height={box.height} still={!play} />
      {frame?.render.asset ? (
        <>
          <View pointerEvents="none" style={[styles.corner, { left: -12 }]}>
            <Sprite asset={frame.render.asset} target={44} mode={play ? "loop" : "static"} />
          </View>
          <View pointerEvents="none" style={[styles.corner, { right: -12, transform: [{ scaleX: -1 }] }]}>
            <Sprite asset={frame.render.asset} target={44} mode={play ? "loop" : "static"} />
          </View>
        </>
      ) : null}
    </View>
  );
});

/** A themed band behind a name (profile headers), with the nameplate scene. */
export const Nameplate = memo(function Nameplate({
  userId,
  loadout,
  play = true,
  align = "center",
  children,
}: {
  userId: string | null | undefined;
  loadout?: Loadout | null;
  play?: boolean;
  align?: "center" | "flex-start";
  children: ReactNode;
}) {
  const fetched = useLoadout(loadout === undefined ? userId : null);
  const l = loadout === undefined ? fetched : loadout;
  const [box, onLayout] = useBox();
  const plate = l?.slots["nameplate.base"];
  if (!plate) return <>{children}</>;
  return (
    <View onLayout={onLayout} style={[styles.plate, { alignSelf: align }]}>
      <Band colors={plate.render.colors ?? []} id={`np-${userId}`} opacities={[0.42, 0.23, 0]} angle={90} radius={10} />
      <SceneLayers layers={plate.render.scene} z="back" width={box.width} height={box.height} still={!play} />
      {children}
      <SceneLayers layers={plate.render.scene} z="front" width={box.width} height={box.height} still={!play} />
    </View>
  );
});

const styles = StyleSheet.create({
  outer: { position: "relative", alignSelf: "stretch" },
  framed: { padding: 2, borderRadius: 14 },
  card: { overflow: "hidden", borderRadius: 12, backgroundColor: theme.surface },
  corner: { position: "absolute", top: -12, zIndex: 20 },
  plate: { position: "relative", overflow: "hidden", borderRadius: 10, paddingHorizontal: 10, paddingVertical: 4 },
});
