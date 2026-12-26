/**
 * A cosmetic sprite sheet played on the UI thread: a frame callback picks the
 * frame and moves sheet.png inside a clipping box, so a playing sprite costs
 * no React renders. "static" (and reduced motion) shows the web's still
 * frame; "once" holds the last frame and calls onDone.
 */
import { pixelScale } from "@glitch/client/cosmetics/sprite-math";
import { Image } from "expo-image";
import { memo, useEffect, useMemo, useRef } from "react";
import { View } from "react-native";
import Animated, { useAnimatedStyle, useFrameCallback, useReducedMotion, useSharedValue } from "react-native-reanimated";
import { scheduleOnRN } from "react-native-worklets";
import { useSheet } from "@/lib/cosmetics";
import { frameAt, frameDurations, sheetSize } from "@/lib/sprite-frame";

export type SpriteMode = "loop" | "once" | "static";

export const Sprite = memo(function Sprite({
  asset,
  target,
  mode = "loop",
  opacity = 1,
  onDone,
}: {
  asset: string;
  /** Rough size in dp of the sheet's larger side. */
  target: number;
  mode?: SpriteMode;
  opacity?: number;
  onDone?: () => void;
}) {
  const loaded = useSheet(asset || undefined);
  const reduced = useReducedMotion();
  const sheet = loaded?.sheet;
  const scale = sheet ? pixelScale(sheet, target) : 1;
  const plan = useMemo(() => {
    if (!sheet) return null;
    return {
      xs: sheet.frames.map((f) => f[0] * scale),
      ys: sheet.frames.map((f) => f[1] * scale),
      durations: frameDurations(sheet),
      full: sheetSize(sheet),
    };
  }, [sheet, scale]);

  const still = loaded?.frame ?? 0;
  const play = !!plan && mode !== "static" && !reduced && plan.durations.length > 1;
  const loop = mode === "loop";
  const index = useSharedValue(still);
  const started = useSharedValue(-1);
  const finished = useSharedValue(false);

  const doneRef = useRef(onDone);
  useEffect(() => {
    doneRef.current = onDone;
  }, [onDone]);
  const notifyDone = useMemo(() => () => doneRef.current?.(), []);

  const xs = plan?.xs ?? [0];
  const ys = plan?.ys ?? [0];
  const durations = plan?.durations ?? [100];

  const frames = useFrameCallback((info) => {
    if (started.value < 0) started.value = info.timestamp;
    const r = frameAt(durations, info.timestamp - started.value, loop);
    if (r.index !== index.value) index.value = r.index;
    if (r.done && !finished.value) {
      finished.value = true;
      scheduleOnRN(notifyDone);
    }
  }, false);

  useEffect(() => {
    started.set(-1);
    finished.set(false);
    index.set(play ? 0 : still);
    frames.setActive(play);
    // A sprite that cannot play still "finishes" so one-shot hosts move on.
    if (!play && mode === "once" && plan) {
      const id = setTimeout(notifyDone, 600);
      return () => clearTimeout(id);
    }
    return () => frames.setActive(false);
  }, [play, still, mode, plan, frames, started, finished, index, notifyDone]);

  const move = useAnimatedStyle(() => {
    const i = index.value;
    return { transform: [{ translateX: -(xs[i] ?? 0) }, { translateY: -(ys[i] ?? 0) }] };
  });

  if (!loaded || !plan || !sheet) return null;
  return (
    <View pointerEvents="none" style={{ width: sheet.w * scale, height: sheet.h * scale, overflow: "hidden", opacity }}>
      <Animated.View style={[{ width: plan.full.width * scale, height: plan.full.height * scale }, move]}>
        <Image
          source={{ uri: loaded.png, headers: loaded.headers }}
          style={{ width: plan.full.width * scale, height: plan.full.height * scale }}
          contentFit="fill"
          cachePolicy="memory-disk"
          recyclingKey={asset}
        />
      </Animated.View>
    </View>
  );
});

/** The sheet size in dp for a given target (hosts that centre on the pivot need it). */
export function useSpriteBox(asset: string | undefined, target: number): { w: number; h: number; px: number; py: number } | null {
  const loaded = useSheet(asset || undefined);
  if (!loaded) return null;
  const s = pixelScale(loaded.sheet, target);
  return { w: loaded.sheet.w * s, h: loaded.sheet.h * s, px: loaded.sheet.pivot[0] * s, py: loaded.sheet.pivot[1] * s };
}
