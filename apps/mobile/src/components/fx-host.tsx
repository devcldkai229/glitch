/**
 * Plays incoming cosmetic triggers (GL-ADR-034/036) like the web FX layer
 * (apps/web/src/components/cosmetics/fx-layer.tsx), in a phone-sized form:
 * an entrance or voice join shows a short banner at the top with the effect
 * bursting over the person's avatar; a first message bursts on that
 * message's avatar in the chat (FirstMessageBurst). The web's full-screen
 * cinematic and screen shake become the same banner here.
 */
import type { Trigger } from "@glitch/client/cosmetics/types";
import { placement } from "@glitch/client/cosmetics/sprite-math";
import { useQuery } from "@tanstack/react-query";
import { memo, useEffect, useState } from "react";
import { StyleSheet, Text, View } from "react-native";
import Animated, { FadeInUp, FadeOutUp } from "react-native-reanimated";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import Svg, { Defs, LinearGradient, Rect, Stop } from "react-native-svg";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { useFx } from "@/lib/fx";
import { tint } from "@/lib/sprite-frame";
import { fonts } from "@/theme";
import { Avatar } from "./avatar";
import { Sprite, useSpriteBox } from "./sprite";

type ProfileRef = { displayName: string; handle: string; avatarSeed?: string | null };

function useProfileRef(userId: string): ProfileRef | undefined {
  const q = useQuery({
    queryKey: ["profile-ref", userId],
    staleTime: 10 * 60_000,
    retry: false,
    queryFn: async () => {
      const r = await api<{ profiles: Record<string, ProfileRef> }>("GET", "/api/bff/live/profiles", { query: { ids: userId } });
      return r.profiles[userId] ?? null;
    },
  });
  return q.data ?? undefined;
}

/** The trigger's sprite burst once, centred on a box of `size` (placement from the item). */
const Burst = memo(function Burst({ t: tr, size, target, onDone }: { t: Trigger; size: number; target: number; onDone?: () => void }) {
  const r = tr.render;
  const dims = useSpriteBox(r.asset || undefined, target * (r.scale ?? 1));
  if (!dims || !r.asset) return null;
  const at = placement(r.anchor, r.offset);
  return (
    <View
      pointerEvents="none"
      style={{
        position: "absolute",
        left: (at.left / 100) * size - dims.px,
        top: (at.top / 100) * size - dims.py,
        zIndex: 10,
        transform: r.rotate ? [{ rotate: `${r.rotate}deg` }] : undefined,
      }}
    >
      <Sprite asset={r.asset} target={target * (r.scale ?? 1)} mode="once" onDone={onDone} />
    </View>
  );
});

function Banner({ t: tr }: { t: Trigger }) {
  const who = useProfileRef(tr.user_id);
  const done = useFx((s) => s.done);
  const [shown, setShown] = useState(true);
  // Reveal order (GL-ADR-036) is collapsed to "together" on the phone; the banner stays ~4 s.
  useEffect(() => {
    const a = setTimeout(() => setShown(false), 4200);
    const b = setTimeout(() => done(tr.trigger_id), 4600);
    return () => {
      clearTimeout(a);
      clearTimeout(b);
    };
  }, [done, tr.trigger_id]);
  const [c0, c1] = tr.render.colors?.length ? tr.render.colors : ["#818cf8", "#22d3ee"];
  const name = who?.displayName ?? t("fx.someone");
  if (!shown) return null;
  return (
    <Animated.View entering={FadeInUp.duration(280)} exiting={FadeOutUp.duration(280)} style={styles.banner} accessibilityLiveRegion="polite">
      <Svg style={StyleSheet.absoluteFill}>
        <Defs>
          <LinearGradient id={`fx-${tr.trigger_id}`} x1="0" y1="0" x2="1" y2="1">
            <Stop offset="0" stopColor={tint(c0, 1) ?? "#818cf8"} stopOpacity={0.45} />
            <Stop offset="1" stopColor={tint(c1 ?? c0, 1) ?? "#22d3ee"} stopOpacity={0.3} />
          </LinearGradient>
        </Defs>
        <Rect width="100%" height="100%" rx={16} fill="#0b0d10" />
        <Rect width="100%" height="100%" rx={16} fill={`url(#fx-${tr.trigger_id})`} />
      </Svg>
      <View style={styles.face}>
        <Avatar name={name} seed={who?.avatarSeed} size={44} />
        <Burst t={tr} size={44} target={112} />
      </View>
      <Text style={styles.line} numberOfLines={2}>
        <Text style={styles.name}>{name}</Text> {tr.kind === "voice_join" ? t("fx.joinedVoice") : t("fx.arrived")}
      </Text>
    </Animated.View>
  );
}

/** Mounted once in the signed-in layout, over every screen. */
export function FxHost() {
  const insets = useSafeAreaInsets();
  const active = useFx((s) => s.active);
  const first = active.findLast((x) => x.kind !== "first_message");
  if (!first) return null;
  return (
    <View pointerEvents="none" style={[styles.host, { top: insets.top + 56 }]}>
      <Banner key={first.trigger_id} t={first} />
    </View>
  );
}

/** A first-message burst on a chat row's avatar (36 dp), when one arrived for it. */
export const FirstMessageBurst = memo(function FirstMessageBurst({ messageId, size }: { messageId: string; size: number }) {
  const tr = useFx((s) => s.active.find((x) => x.kind === "first_message" && x.message_id === messageId));
  const done = useFx((s) => s.done);
  if (!tr) return null;
  return <Burst t={tr} size={size} target={size * 2.6} onDone={() => done(tr.trigger_id)} />;
});

const styles = StyleSheet.create({
  host: { position: "absolute", left: 0, right: 0, alignItems: "center", zIndex: 70 },
  banner: {
    flexDirection: "row",
    alignItems: "center",
    gap: 12,
    paddingVertical: 10,
    paddingLeft: 12,
    paddingRight: 20,
    borderRadius: 16,
    maxWidth: "90%",
    overflow: "visible",
  },
  face: { width: 44, height: 44, overflow: "visible" },
  line: { color: "#fff", fontFamily: fonts.body, fontSize: 14, flexShrink: 1 },
  name: { fontFamily: fonts.bodyBold },
});

/** A voice-join burst on the joiner's voice tile (the banner owns the trigger's lifetime). */
export const VoiceJoinBurst = memo(function VoiceJoinBurst({ userId, channelId, size }: { userId: string; channelId: string; size: number }) {
  const tr = useFx((s) => s.active.find((x) => x.kind === "voice_join" && x.user_id === userId && x.channel_id === channelId));
  const [over, setOver] = useState<string | null>(null);
  if (!tr || over === tr.trigger_id) return null;
  return <Burst t={tr} size={size} target={size * 1.6} onDone={() => setOver(tr.trigger_id)} />;
});
