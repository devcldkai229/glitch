/**
 * Gift effects over the live player (GL-ADR-042), like the web GiftOverlay:
 * each gift frame from the lane plays its pinned Cosmetics effect once where
 * its designer placed it (sprite, SVGA, or the poster of a video gift) and a
 * banner says who sent what. A per-device toggle hides the effects; banners
 * stay. Reaction bubbles float up from the bottom.
 */
import type { GiftEffect, GiftTier } from "@glitch/client/live/flares";
import { refKey, TIER_HEIGHT, TIER_TARGET } from "@glitch/client/live/flares";
import { placement } from "@glitch/client/cosmetics/sprite-math";
import type { Bilingual } from "@glitch/client/cosmetics/types";
import { Ionicons } from "@expo/vector-icons";
import { Image } from "expo-image";
import { memo, useEffect, useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import Animated, { FadeIn, FadeOut, useReducedMotion } from "react-native-reanimated";
import { locale, t } from "@/i18n";
import { sessionHeaders } from "@/lib/api";
import { useGiftEffects, useGifts, type ArrivedGift, type ProfileRef, type ReactionBurst } from "@/lib/live";
import { storage } from "@/lib/storage";
import { fonts } from "@/theme";
import { Sprite, useSpriteBox } from "../sprite";
import { isSvgaKey, isVideoKey, SvgaMovie, videoPosterUrl } from "../svga-movie";

const HIDE_KEY = "glitch.live.hideGiftEffects";

export const pickName = (b: Bilingual | undefined) => (b ? (locale === "vi" ? b.vi : b.en) || b.en : "");

function useTimeout(ms: number, fn: () => void) {
  useEffect(() => {
    const id = setTimeout(fn, ms);
    return () => clearTimeout(id);
  }, [ms, fn]);
}

/** A sprite gift centred on its placement point, sized for its tier. */
function SpriteGift({ effect, tier, box, onDone }: { effect: GiftEffect; tier: GiftTier; box: { width: number; height: number }; onDone: () => void }) {
  const target = (TIER_TARGET[tier] ?? 200) * 0.75; // the phone player is smaller than the web stage
  const dims = useSpriteBox(effect.render.asset, target);
  if (!dims) return null;
  const at = placement(effect.render.anchor, effect.render.offset);
  return (
    <View style={{ position: "absolute", left: (at.left / 100) * box.width - dims.w / 2, top: (at.top / 100) * box.height - dims.h / 2 }}>
      <Sprite asset={effect.render.asset} target={target} mode="once" onDone={onDone} />
    </View>
  );
}

/** An SVGA gift: the designer's box (fractions of the player) or the tier height with the movie's aspect. */
function MovieGift({ effect, tier, box, onDone }: { effect: GiftEffect; tier: GiftTier; box: { width: number; height: number }; onDone: () => void }) {
  const [aspect, setAspect] = useState(1);
  const r = effect.render;
  const size = r.box
    ? { width: r.box[0] * box.width, height: r.box[1] * box.height }
    : (() => {
        const height = ((TIER_HEIGHT[tier] ?? 60) / 100) * box.height;
        return { width: height * aspect, height };
      })();
  const at = placement(undefined, r.offset);
  return (
    <SvgaMovie
      asset={r.asset}
      mode="once"
      onDone={onDone}
      onReady={(s) => setAspect(s.width / Math.max(1, s.height))}
      style={{ position: "absolute", left: (at.left / 100) * box.width - size.width / 2, top: (at.top / 100) * box.height - size.height / 2, ...size }}
    />
  );
}

/** A video gift on the phone: its poster for a few seconds (WebM alpha is web-only for now). */
function PosterGift({ effect, tier, box, onDone }: { effect: GiftEffect; tier: GiftTier; box: { width: number; height: number }; onDone: () => void }) {
  useTimeout(3_000, onDone);
  const uri = videoPosterUrl(effect.render.asset);
  if (!uri) return null;
  const h = ((TIER_HEIGHT[tier] ?? 60) / 100) * box.height;
  const at = placement(undefined, effect.render.offset);
  return (
    <Animated.View entering={FadeIn} exiting={FadeOut} style={{ position: "absolute", left: (at.left / 100) * box.width - h / 2, top: (at.top / 100) * box.height - h / 2 }}>
      <Image source={{ uri, headers: sessionHeaders() }} style={{ width: h, height: h }} contentFit="contain" />
    </Animated.View>
  );
}

const GiftEffectView = memo(function GiftEffectView({
  gift,
  effect,
  box,
  onDone,
}: {
  gift: ArrivedGift;
  effect: GiftEffect | undefined;
  box: { width: number; height: number };
  onDone: (id: string) => void;
}) {
  const done = useState(() => () => onDone(gift.gift_send_id))[0];
  // A safety net: a movie runs its own length, but nothing stays past 20 s.
  useTimeout(isSvgaKey(effect?.render.asset) ? 20_000 : 6_000, done);
  if (!effect?.render.asset) return null;
  const asset = effect.render.asset;
  if (isSvgaKey(asset)) return <MovieGift effect={effect} tier={gift.tier} box={box} onDone={done} />;
  if (isVideoKey(asset)) return <PosterGift effect={effect} tier={gift.tier} box={box} onDone={done} />;
  return <SpriteGift effect={effect} tier={gift.tier} box={box} onDone={done} />;
});

function Banner({ gift, name, giftName }: { gift: ArrivedGift; name: string; giftName: string }) {
  const [gone, setGone] = useState(false);
  useEffect(() => {
    const id = setTimeout(() => setGone(true), 4_000);
    return () => clearTimeout(id);
  }, []);
  if (gone) return null;
  return (
    <Animated.View entering={FadeIn.duration(200)} exiting={FadeOut.duration(200)} style={[styles.banner, gift.tier === "EPIC" && styles.epic]}>
      <Ionicons name="gift" size={12} color="#fff" />
      <Text style={styles.bannerText} numberOfLines={1}>
        {t("live.sentBy", { name, qty: gift.quantity, gift: giftName })}
      </Text>
    </Animated.View>
  );
}

function Bubble({ b }: { b: ReactionBurst }) {
  const reduced = useReducedMotion();
  const rise = {
    from: { transform: [{ translateY: 0 }, { scale: 1 }], opacity: 1 },
    to: { transform: [{ translateY: -150 }, { scale: 1.4 }], opacity: 0 },
  };
  return (
    <Animated.Text
      style={[
        styles.bubble,
        { left: `${b.left}%` },
        reduced ? null : ({ animationName: rise, animationDuration: 1500, animationFillMode: "forwards", animationTimingFunction: "ease-out" } as object),
      ]}
    >
      {b.emoji}
    </Animated.Text>
  );
}

export function GiftOverlay({
  gifts,
  bursts,
  names,
  box,
  onGiftDone,
}: {
  gifts: ArrivedGift[];
  bursts: ReactionBurst[];
  names: Record<string, ProfileRef> | undefined;
  box: { width: number; height: number };
  onGiftDone: (id: string) => void;
}) {
  const [hide, setHide] = useState(() => storage.getString(HIDE_KEY) === "1");
  const catalog = useGifts(gifts.length > 0);
  const effects = useGiftEffects(gifts.map((g) => g.effect));
  const giftNames = Object.fromEntries((catalog.data?.items ?? []).map((g) => [g.sku, g.name]));
  const toggle = () => {
    storage.set(HIDE_KEY, hide ? "0" : "1");
    setHide(!hide);
  };
  return (
    <View style={StyleSheet.absoluteFill} pointerEvents="box-none">
      <View style={[StyleSheet.absoluteFill, styles.clip]} pointerEvents="none">
        {!hide && box.width > 0
          ? gifts.map((g) => <GiftEffectView key={g.gift_send_id} gift={g} effect={effects.data?.[refKey(g.effect)]} box={box} onDone={onGiftDone} />)
          : null}
        {bursts.map((b) => (
          <Bubble key={b.id} b={b} />
        ))}
        <View style={styles.banners} accessibilityLiveRegion="polite">
          {gifts.map((g) => (
            <Banner key={g.gift_send_id} gift={g} name={names?.[g.sender_id]?.displayName ?? t("fx.someone")} giftName={pickName(giftNames[g.sku]) || g.sku} />
          ))}
        </View>
      </View>
      <Pressable
        onPress={toggle}
        style={styles.eye}
        accessibilityRole="switch"
        accessibilityState={{ checked: !hide }}
        accessibilityLabel={hide ? t("live.showEffects") : t("live.hideEffects")}
        hitSlop={8}
      >
        <Ionicons name={hide ? "eye-off" : "eye"} size={16} color="#fff" />
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  clip: { overflow: "hidden" },
  banners: { position: "absolute", left: 8, bottom: 8, maxWidth: "75%", gap: 4, alignItems: "flex-start" },
  banner: {
    flexDirection: "row",
    alignItems: "center",
    gap: 4,
    backgroundColor: "rgba(0,0,0,0.6)",
    borderRadius: 999,
    paddingHorizontal: 10,
    paddingVertical: 4,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: "rgba(255,255,255,0.15)",
  },
  epic: { borderColor: "rgba(252,211,77,0.7)", borderWidth: 1 },
  bannerText: { color: "#fff", fontFamily: fonts.bodyMedium, fontSize: 12, flexShrink: 1 },
  bubble: { position: "absolute", bottom: 8, fontSize: 22 },
  eye: { position: "absolute", top: 8, right: 8, width: 30, height: 30, borderRadius: 15, backgroundColor: "rgba(0,0,0,0.5)", alignItems: "center", justifyContent: "center" },
});
