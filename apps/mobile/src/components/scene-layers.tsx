/**
 * Scene layers (GL-ADR-037) on the phone, following the web renderer
 * (apps/web/src/components/cosmetics/scene.tsx): glow, ring, rays, beam,
 * sparkles, gradient, vignette and sprite layers, drawn with react-native-svg
 * and animated by Reanimated CSS animations on the UI thread (pulse, spin,
 * float, flicker, sweep, twinkle, and A→B motion). Sizes that the web gives in
 * container units are fractions of the host box here, so the host passes its
 * size. Still when `still` is set or the system asks for reduced motion.
 */
import type { SceneLayer } from "@glitch/client/cosmetics/types";
import { memo, useId, useMemo } from "react";
import { StyleSheet, View, type ViewStyle } from "react-native";
import Animated, { useReducedMotion } from "react-native-reanimated";
import Svg, { Circle, Defs, Ellipse, LinearGradient, Path, RadialGradient, Rect, Stop } from "react-native-svg";
import { Sprite } from "./sprite";

const ANIM_MS: Record<string, number> = { pulse: 3000, spin: 12000, float: 4000, flicker: 2400, sweep: 3200, twinkle: 2000 };

const col = (l: SceneLayer, i: number, fallback: string) => l.colors?.[i] ?? l.colors?.[0] ?? fallback;

/** Deterministic pseudo-random in [0,1), same as the web. */
function rand(seed: number): number {
  const x = Math.sin(seed * 12.9898 + 78.233) * 43758.5453;
  return x - Math.floor(x);
}

/** An svg-safe unique id (React's ids contain colons, which break url(#…)). */
const useSvgId = () => `fx${useId().replace(/[^a-zA-Z0-9]/g, "")}`;

type Box = { width: number; height: number };

/** Base transform of a layer (turn and mirror) as a Reanimated keyframe-friendly list. */
function baseTransform(rot: number, flip: boolean, extra: Record<string, number | string>[] = []) {
  return [{ rotate: `${rot}deg` }, ...(flip ? [{ scaleX: -1 }] : []), ...extra];
}

/** CSS-style animation props for one layer (none when still or not animated). */
function useAnim(l: SceneLayer, still: boolean, w: number): ViewStyle {
  const a = l.anim && l.anim !== "none" ? l.anim : null;
  const op = l.opacity ?? 1;
  const rot = l.type === "beam" ? (l.angle ?? l.rotate ?? 0) : (l.rotate ?? 0);
  const flip = !!l.flip;
  const speed = Math.max(0.1, l.speed || 1);
  return useMemo(() => {
    if (!a || still || a === "twinkle") return {};
    const duration = Math.round((ANIM_MS[a] ?? 3000) / speed);
    let frames: Record<string, ViewStyle>;
    switch (a) {
      case "pulse":
        frames = {
          "0%": { transform: baseTransform(rot, flip, [{ scale: 1 }]) as ViewStyle["transform"], opacity: op },
          "50%": { transform: baseTransform(rot, flip, [{ scale: 1.12 }]) as ViewStyle["transform"], opacity: op * 0.65 },
          "100%": { transform: baseTransform(rot, flip, [{ scale: 1 }]) as ViewStyle["transform"], opacity: op },
        };
        break;
      case "spin":
        frames = {
          from: { transform: [{ rotate: `${rot}deg` }] },
          to: { transform: [{ rotate: `${rot + 360}deg` }] },
        };
        break;
      case "float":
        frames = {
          "0%": { transform: [{ translateY: 0 }, ...baseTransform(rot, flip)] as ViewStyle["transform"] },
          "50%": { transform: [{ translateY: -6 }, ...baseTransform(rot, flip)] as ViewStyle["transform"] },
          "100%": { transform: [{ translateY: 0 }, ...baseTransform(rot, flip)] as ViewStyle["transform"] },
        };
        break;
      case "flicker":
        frames = {
          "0%": { opacity: op },
          "42%": { opacity: op * 0.55 },
          "48%": { opacity: op * 0.9 },
          "70%": { opacity: op * 0.7 },
          "100%": { opacity: op },
        };
        break;
      case "sweep":
        frames = {
          "0%": { transform: [{ translateX: -w }, { rotate: `${rot}deg` }], opacity: 0 },
          "20%": { opacity: op },
          "80%": { opacity: op },
          "100%": { transform: [{ translateX: w }, { rotate: `${rot}deg` }], opacity: 0 },
        };
        break;
      default:
        return {};
    }
    return {
      animationName: frames,
      animationDuration: duration,
      animationIterationCount: "infinite",
      animationTimingFunction: a === "spin" || a === "sweep" ? "linear" : "ease-in-out",
    } as ViewStyle;
  }, [a, still, speed, rot, flip, op, w]);
}

/** Twinkling dots spread over an area. */
function Sparkles({ l, still, w, h }: { l: SceneLayer; still: boolean; w: number; h: number }) {
  // The phone draws at most 40 (the web allows 80): each dot is its own view.
  const n = Math.max(1, Math.min(40, l.count || 24));
  const speed = Math.max(0.1, l.speed || 1);
  const dots = useMemo(
    () =>
      Array.from({ length: n }, (_, i) => {
        const size = 2 + rand(i + 1) * 4;
        const dur = Math.round(((1.4 + rand(i + 7) * 2.4) / speed) * 1000);
        return { i, size, dur, left: rand(i + 3) * w, top: rand(i + 5) * h, delay: -Math.round(rand(i + 11) * dur) };
      }),
    [n, speed, w, h],
  );
  const twinkle = useMemo(
    () => ({
      "0%": { opacity: 0.15, transform: [{ scale: 0.6 }] },
      "50%": { opacity: 1, transform: [{ scale: 1 }] },
      "100%": { opacity: 0.15, transform: [{ scale: 0.6 }] },
    }),
    [],
  );
  return (
    <View style={{ width: w, height: h }}>
      {dots.map((d) => (
        <Animated.View
          key={d.i}
          style={[
            {
              position: "absolute",
              left: d.left - d.size / 2,
              top: d.top - d.size / 2,
              width: d.size,
              height: d.size,
              borderRadius: d.size,
              backgroundColor: col(l, d.i % 2, "#ffffff"),
              boxShadow: `0 0 ${d.size * 2}px ${col(l, 0, "#fde68a")}`,
              opacity: still ? 0.7 : undefined,
            },
            still
              ? null
              : ({
                  animationName: twinkle,
                  animationDuration: d.dur,
                  animationDelay: d.delay,
                  animationIterationCount: "infinite",
                  animationTimingFunction: "ease-in-out",
                } as ViewStyle),
          ]}
        />
      ))}
    </View>
  );
}

/** The drawing of one layer at size w×h (box-relative layers get the box). */
function Art({ l, still, w, h }: { l: SceneLayer; still: boolean; w: number; h: number }) {
  const id = useSvgId();
  const soft = (d: number) => l.softness ?? d;
  switch (l.type) {
    case "sprite":
      // Centred on the layer point by its own size.
      return l.asset ? (
        <View style={styles.centre}>
          <Sprite asset={l.asset} target={120 * (l.scale || 1)} mode={still ? "static" : "loop"} />
        </View>
      ) : null;
    case "glow":
      return (
        <Svg width={w} height={h}>
          <Defs>
            <RadialGradient id={id} cx="50%" cy="50%" r="50%">
              <Stop offset="0" stopColor={col(l, 0, "#fde68a")} stopOpacity={1} />
              <Stop offset={(0.35 + soft(0.5) * 0.25).toFixed(2)} stopColor={col(l, 1, "#f59e0b")} stopOpacity={0.55} />
              <Stop offset="1" stopColor={col(l, 1, "#f59e0b")} stopOpacity={0} />
            </RadialGradient>
          </Defs>
          <Ellipse cx={w / 2} cy={h / 2} rx={w / 2} ry={h / 2} fill={`url(#${id})`} />
        </Svg>
      );
    case "ring": {
      const t = 2 + soft(0.3) * 6;
      const r = w / 2 - t * 2;
      return (
        <Svg width={w} height={w}>
          <Circle cx={w / 2} cy={w / 2} r={Math.max(1, r)} stroke={col(l, 1, "#f59e0b")} strokeOpacity={0.35} strokeWidth={t * 3} fill="none" />
          <Circle cx={w / 2} cy={w / 2} r={Math.max(1, r)} stroke={col(l, 0, "#fde68a")} strokeWidth={t} fill="none" />
        </Svg>
      );
    }
    case "rays": {
      const n = Math.max(3, Math.min(48, l.count || 14));
      const sector = (Math.PI * 2) / n;
      const c = w / 2;
      const paths = Array.from({ length: n }, (_, i) => {
        const a0 = i * sector - Math.PI / 2;
        const a1 = a0 + sector * 0.28;
        return `M${c},${c} L${c + Math.cos(a0) * c},${c + Math.sin(a0) * c} A${c},${c} 0 0 1 ${c + Math.cos(a1) * c},${c + Math.sin(a1) * c} Z`;
      }).join(" ");
      return (
        <Svg width={w} height={w}>
          <Defs>
            <RadialGradient id={id} cx="50%" cy="50%" r="50%">
              <Stop offset={(soft(0.4) * 0.3).toFixed(2)} stopColor={col(l, 0, "#fde68a")} stopOpacity={1} />
              <Stop offset="0.7" stopColor={col(l, 0, "#fde68a")} stopOpacity={0} />
            </RadialGradient>
          </Defs>
          <Path d={paths} fill={`url(#${id})`} />
        </Svg>
      );
    }
    case "beam":
      return (
        <Svg width={w} height={h}>
          <Defs>
            <LinearGradient id={id} x1="0" y1="0" x2="1" y2="0">
              <Stop offset="0" stopColor={col(l, 0, "#ffffff")} stopOpacity={0} />
              <Stop offset="0.5" stopColor={col(l, 0, "#ffffff")} stopOpacity={0.85} />
              <Stop offset="1" stopColor={col(l, 0, "#ffffff")} stopOpacity={0} />
            </LinearGradient>
          </Defs>
          <Rect width={w} height={h} rx={h / 2} fill={`url(#${id})`} />
        </Svg>
      );
    case "sparkles":
      return <Sparkles l={l} still={still} w={w} h={h} />;
    case "gradient": {
      const colors = l.colors?.length ? l.colors : ["#f97316", "#7c3aed"];
      const a = ((l.angle ?? 135) * Math.PI) / 180;
      return (
        <Svg width={w} height={h}>
          <Defs>
            <LinearGradient
              id={id}
              x1={(0.5 - Math.sin(a) / 2).toFixed(3)}
              y1={(0.5 + Math.cos(a) / 2).toFixed(3)}
              x2={(0.5 + Math.sin(a) / 2).toFixed(3)}
              y2={(0.5 - Math.cos(a) / 2).toFixed(3)}
            >
              {colors.map((c, i) => (
                <Stop key={i} offset={colors.length === 1 ? "0" : (i / (colors.length - 1)).toFixed(3)} stopColor={c} />
              ))}
            </LinearGradient>
          </Defs>
          <Rect width={w} height={h} fill={`url(#${id})`} />
        </Svg>
      );
    }
    case "vignette":
      return (
        <Svg width={w} height={h}>
          <Defs>
            <RadialGradient id={id} cx={`${l.x * 100}%`} cy={`${l.y * 100}%`} r="75%">
              <Stop offset={(0.25 + soft(0.5) * 0.4).toFixed(2)} stopColor={col(l, 0, "#000000")} stopOpacity={0} />
              <Stop offset="1" stopColor={col(l, 0, "#000000")} stopOpacity={1} />
            </RadialGradient>
          </Defs>
          <Rect width={w} height={h} fill={`url(#${id})`} />
        </Svg>
      );
    default:
      return null;
  }
}

/** Size of a layer in dp inside a box (the web's cqw/cqh). */
function layerSize(l: SceneLayer, box: Box): { w: number; h: number } {
  switch (l.type) {
    case "gradient":
    case "vignette":
      return { w: box.width, h: box.height };
    case "beam":
      return { w: (l.w ?? 1.2) * box.width, h: (l.h ?? 0.18) * box.height };
    case "sparkles":
      return { w: (l.w ?? 1) * box.width, h: (l.h ?? 1) * box.height };
    case "glow": {
      const w = (l.w ?? 0.6) * box.width;
      return { w, h: l.h ? l.h * box.height : w };
    }
    case "sprite":
      return { w: 0, h: 0 };
    default: {
      const w = (l.w ?? 0.6) * box.width;
      return { w, h: w };
    }
  }
}

const Layer = memo(function Layer({ l, box, still }: { l: SceneLayer; box: Box; still: boolean }) {
  const { w, h } = layerSize(l, box);
  const fill = l.type === "gradient" || l.type === "vignette";
  const anim = useAnim(l, still, w);
  const m = !fill && !still ? l.motion : undefined;
  const at = l.motion && !fill ? l.motion.from : [l.x, l.y];
  const motion = useMemo((): ViewStyle => {
    if (!m) return {};
    const dx = (m.to[0] - m.from[0]) * box.width;
    const dy = (m.to[1] - m.from[1]) * box.height;
    return {
      animationName: { from: { transform: [{ translateX: 0 }, { translateY: 0 }] }, to: { transform: [{ translateX: dx }, { translateY: dy }] } },
      animationDuration: Math.max(50, m.duration_ms),
      animationDelay: m.delay_ms ?? 0,
      animationTimingFunction: m.easing ?? "ease-in-out",
      animationIterationCount: m.repeat === "once" ? 1 : "infinite",
      animationDirection: m.repeat === "pingpong" ? "alternate" : "normal",
      animationFillMode: "both",
    } as ViewStyle;
  }, [m, box.width, box.height]);

  const op = l.opacity ?? 1;
  const rot = l.type === "beam" ? (l.angle ?? l.rotate ?? 0) : (l.rotate ?? 0);
  const blend = l.blend ?? (fill ? "normal" : "screen");
  const visualStyle: ViewStyle = {
    position: "absolute",
    // Sprites centre themselves on their own size.
    left: l.type === "sprite" ? 0 : -w / 2,
    top: l.type === "sprite" ? 0 : -h / 2,
    opacity: op,
    transform: fill ? undefined : (baseTransform(rot, !!l.flip) as ViewStyle["transform"]),
    mixBlendMode: blend as ViewStyle["mixBlendMode"],
  };
  const inner = (
    <Animated.View style={[visualStyle, anim]}>
      <Art l={l} still={still} w={w} h={h} />
    </Animated.View>
  );
  if (fill) return <View style={StyleSheet.absoluteFill}>{inner}</View>;
  return (
    <Animated.View style={[{ position: "absolute", left: at[0] * box.width, top: at[1] * box.height, width: 0, height: 0, overflow: "visible" }, motion]}>
      {inner}
    </Animated.View>
  );
});

/**
 * The layers of one depth ("back" under the host content, "front" over it),
 * filling the host box. The host must be positioned and pass its size.
 */
export const SceneLayers = memo(function SceneLayers({
  layers,
  z = "front",
  width,
  height,
  still = false,
}: {
  layers?: SceneLayer[];
  z?: "front" | "back";
  width: number;
  height: number;
  still?: boolean;
}) {
  const reduced = useReducedMotion();
  const list = useMemo(() => (layers ?? []).filter((l) => (l.z ?? "front") === z), [layers, z]);
  if (list.length === 0 || width <= 0 || height <= 0) return null;
  const box = { width, height };
  return (
    <View pointerEvents="none" style={[StyleSheet.absoluteFill, { zIndex: z === "back" ? 0 : 20 }]}>
      {list.map((l, i) => (
        <Layer key={i} l={l} box={box} still={still || reduced} />
      ))}
    </View>
  );
});

const styles = StyleSheet.create({
  // A sprite layer: its centre on the layer point (the sprite's own size is unknown here).
  centre: { transform: [{ translateX: "-50%" }, { translateY: "-50%" }] },
});
