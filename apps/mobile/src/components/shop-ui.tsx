/**
 * Shared pieces of the shop and the Studio: a preview of a look on the
 * viewer's own profile card, an item's still thumbnail, and labels.
 */
import type { Bilingual, CatalogItem, Loadout, SlotKey } from "@glitch/client/cosmetics/types";
import { useQuery } from "@tanstack/react-query";
import { useIsFocused } from "expo-router";
import { memo } from "react";
import { StyleSheet, Text, View } from "react-native";
import { locale, t } from "@/i18n";
import { getShell } from "@/lib/bff";
import { qk } from "@/lib/query";
import { colors, fonts, radius, space } from "@/theme";
import { Avatar } from "./avatar";
import { DecoratedAvatar } from "./decorated-avatar";
import { Nameplate, ProfileDecor } from "./profile-decor";
import { Sprite } from "./sprite";

export const bi = (b: Bilingual | undefined) => (b ? (locale === "vi" ? b.vi : b.en) || b.en : "");

const SLOT_LABEL: Record<SlotKey, string> = {
  "avatar.frame": "shop.slots.avatarFrame",
  "avatar.aura": "shop.slots.avatarAura",
  "nameplate.base": "shop.slots.nameplate",
  "profile.frame": "shop.slots.profileFrame",
  "profile.effect": "shop.slots.profileEffect",
  "community.entrance": "shop.slots.entrance",
  "message.first": "shop.slots.firstMessage",
};
export const slotLabel = (s: SlotKey | undefined) => (s ? t(SLOT_LABEL[s]) : "");
export const rarityLabel = (r: CatalogItem["rarity"]) => t(`shop.rarity.${r}`);

export function useMe() {
  return useQuery({ queryKey: qk.shell, queryFn: getShell }).data?.me ?? null;
}

/** The viewer's card wearing `look` (sprites play while the screen is in front). */
export const LookPreview = memo(function LookPreview({ look }: { look: Loadout | null }) {
  const me = useMe();
  const focused = useIsFocused();
  if (!me) return null;
  return (
    <ProfileDecor userId={me.id} loadout={look} play={focused}>
      <View style={styles.card}>
        <View style={styles.avatarPad}>
          <DecoratedAvatar userId={me.id} loadout={look} size={72} animate={focused}>
            <Avatar name={me.displayName} seed={me.avatarSeed} size={72} />
          </DecoratedAvatar>
        </View>
        <Nameplate userId={me.id} loadout={look} play={focused}>
          <Text style={styles.name} numberOfLines={1}>
            {me.displayName}
          </Text>
        </Nameplate>
        <Text style={styles.handle}>@{me.handle}</Text>
      </View>
    </ProfileDecor>
  );
});

/** An item's picture: a still sprite frame, or its colours when it is a scene only. */
export const ItemThumb = memo(function ItemThumb({ item, size = 44 }: { item: CatalogItem; size?: number }) {
  const [a, b] = item.render.colors ?? [];
  return (
    <View style={[styles.thumb, { width: size, height: size, backgroundColor: a ? `${a}33` : colors.surface2, borderColor: b ?? a ?? colors.border }]}>
      {item.render.asset && !item.render.asset.startsWith("svga/") && !item.render.asset.startsWith("video/") ? (
        <Sprite asset={item.render.asset} target={size - 6} mode="static" />
      ) : (
        <Text style={styles.thumbText}>✦</Text>
      )}
    </View>
  );
});

const styles = StyleSheet.create({
  card: { alignItems: "center", paddingVertical: space.lg, gap: 4 },
  avatarPad: { padding: 26 },
  name: { color: colors.text, fontFamily: fonts.display, fontSize: 18 },
  handle: { color: colors.muted, fontFamily: fonts.body, fontSize: 13 },
  thumb: { borderRadius: radius.md, borderWidth: 1, alignItems: "center", justifyContent: "center", overflow: "hidden" },
  thumbText: { color: colors.text, fontSize: 18 },
});
