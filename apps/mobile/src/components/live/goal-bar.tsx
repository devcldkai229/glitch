/**
 * The live's gift goal over the video (viewers and host): title, overall
 * progress and each part. Glows once when it is reached (not with reduced
 * motion).
 */
import { Ionicons } from "@expo/vector-icons";
import { useEffect, useRef, useState } from "react";
import { StyleSheet, Text, View } from "react-native";
import Animated, { FadeIn, useReducedMotion } from "react-native-reanimated";
import { t } from "@/i18n";
import { goalPercent, type LiveGoal } from "@/lib/live-mod";
import { fonts, radius, space } from "@/theme";

export function GoalBar({ goal, giftName }: { goal: LiveGoal; giftName: (sku: string) => string }) {
  const pct = goalPercent(goal);
  const reduced = useReducedMotion();
  const [glow, setGlow] = useState(false);
  const was = useRef(goal.reached);
  useEffect(() => {
    const first = goal.reached && !was.current;
    was.current = goal.reached;
    if (!first || reduced) return;
    const on = setTimeout(() => setGlow(true), 0);
    const off = setTimeout(() => setGlow(false), 2400);
    return () => {
      clearTimeout(on);
      clearTimeout(off);
    };
  }, [goal.reached, reduced]);

  return (
    <Animated.View
      entering={reduced ? undefined : FadeIn}
      style={[styles.box, goal.reached && styles.reached, glow && styles.glow]}
      accessibilityRole="progressbar"
      accessibilityLabel={t("liveGoal.aria", { title: goal.title, n: pct })}
      accessibilityValue={{ min: 0, max: 100, now: pct }}
    >
      <View style={styles.head}>
        <Ionicons name={goal.reached ? "trophy" : "flag"} size={12} color={goal.reached ? "#fcd34d" : "#fda4af"} />
        <Text style={styles.title} numberOfLines={1}>
          {goal.title}
        </Text>
        <Text style={styles.pct}>{pct}%</Text>
      </View>
      <View style={styles.track}>
        <View style={[styles.fill, { width: `${pct}%` }, goal.reached && { backgroundColor: "#fcd34d" }]} />
      </View>
      <View style={styles.parts}>
        {goal.target_coins ? (
          <Text style={styles.part}>
            🪙 {goal.progress_coins.toLocaleString()}/{goal.target_coins.toLocaleString()}
          </Text>
        ) : null}
        {goal.items.map((it) => (
          <Text key={it.gift_id} style={styles.part} numberOfLines={1}>
            🎁 {giftName(it.sku)} {Math.min(it.progress, it.quantity)}/{it.quantity}
          </Text>
        ))}
      </View>
    </Animated.View>
  );
}

const styles = StyleSheet.create({
  box: { backgroundColor: "rgba(0,0,0,0.55)", borderRadius: radius.md, paddingHorizontal: space.sm, paddingVertical: 6, gap: 4, maxWidth: 260 },
  reached: { borderWidth: 1, borderColor: "rgba(252,211,77,0.7)" },
  glow: { shadowColor: "#fcd34d", shadowOpacity: 0.8, shadowRadius: 16, elevation: 12 },
  head: { flexDirection: "row", alignItems: "center", gap: 4 },
  title: { flex: 1, color: "#fff", fontFamily: fonts.bodyBold, fontSize: 12 },
  pct: { color: "#fff", fontFamily: fonts.bodyMedium, fontSize: 11 },
  track: { height: 5, borderRadius: 3, backgroundColor: "rgba(255,255,255,0.2)", overflow: "hidden" },
  fill: { height: 5, borderRadius: 3, backgroundColor: "#fb7185" },
  parts: { flexDirection: "row", flexWrap: "wrap", columnGap: space.sm },
  part: { color: "rgba(255,255,255,0.85)", fontFamily: fonts.body, fontSize: 11 },
});
