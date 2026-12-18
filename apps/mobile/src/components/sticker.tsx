/**
 * Stickers on the phone: one in a message (no bubble, at most 140 dp, emoji
 * 88 dp, source aspect ratio so nothing shifts while it loads; reduced
 * motion shows the still frame), and the picker (recents, packs, search).
 */
import type { StickerWire } from "@glitch/client/messaging/wire";
import { Ionicons } from "@expo/vector-icons";
import { Image } from "expo-image";
import { memo, useState } from "react";
import { FlatList, Modal, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { useReducedMotion } from "react-native-reanimated";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { locale, t } from "@/i18n";
import { sessionHeaders } from "@/lib/api";
import { stickerUrl, useStickerPack, useStickerPacks, useStickerRecents, useStickerSearch, type StickerItem, type StickerPack } from "@/lib/stickers";
import { colors, fonts, radius, space } from "@/theme";

const label = (s: { name: string; name_vi?: string }) => (locale === "vi" ? s.name_vi : s.name) || s.name;

export const MessageSticker = memo(function MessageSticker({ sticker }: { sticker: StickerWire }) {
  const reduced = useReducedMotion();
  const [failed, setFailed] = useState(false);
  const max = sticker.emoji ? 88 : 140;
  const ratio = sticker.width > 0 && sticker.height > 0 ? sticker.width / sticker.height : 1;
  const w = ratio >= 1 ? max : Math.round(max * ratio);
  const h = ratio >= 1 ? Math.round(max / ratio) : max;
  const name = label(sticker);
  if (failed) {
    return (
      <Text style={styles.fallback}>
        {sticker.emoji ?? "🖼"} {name}
      </Text>
    );
  }
  return (
    <Image
      source={{ uri: stickerUrl(sticker.id, reduced || !sticker.animated), headers: sessionHeaders() }}
      style={{ width: w, height: h, marginTop: 4 }}
      contentFit="contain"
      cachePolicy="memory-disk"
      recyclingKey={sticker.id}
      accessibilityLabel={name}
      onError={() => setFailed(true)}
      autoplay={!reduced}
    />
  );
});

const Cell = memo(function Cell({ s, onPick }: { s: StickerItem; onPick: (s: StickerItem) => void }) {
  return (
    <Pressable style={styles.cell} onPress={() => onPick(s)} accessibilityRole="button" accessibilityLabel={label(s)}>
      <Image source={{ uri: stickerUrl(s.id, true), headers: sessionHeaders() }} style={styles.cellImg} contentFit="contain" cachePolicy="memory-disk" recyclingKey={s.id} />
    </Pressable>
  );
});

function Grid({ items, onPick, onEnd }: { items: StickerItem[]; onPick: (s: StickerItem) => void; onEnd?: () => void }) {
  return (
    <FlatList
      data={items}
      keyExtractor={(s) => s.id}
      numColumns={4}
      renderItem={({ item }) => <Cell s={item} onPick={onPick} />}
      onEndReached={onEnd}
      onEndReachedThreshold={0.5}
      style={styles.grid}
      ListEmptyComponent={<Text style={styles.empty}>{t("stickers.empty")}</Text>}
    />
  );
}

function PackGrid({ pack, onPick }: { pack: StickerPack; onPick: (s: StickerItem) => void }) {
  const q = useStickerPack(pack.id);
  const items = q.data?.pages.flatMap((p) => p.items) ?? [];
  return <Grid items={items} onPick={onPick} onEnd={() => (q.hasNextPage && !q.isFetchingNextPage ? void q.fetchNextPage() : undefined)} />;
}

export function StickerPicker({ open, onClose, onPick }: { open: boolean; onClose: () => void; onPick: (s: StickerItem, packName?: string) => void }) {
  const insets = useSafeAreaInsets();
  const packs = useStickerPacks(open);
  const recents = useStickerRecents(open);
  const [tab, setTab] = useState<string>("recent");
  const [q, setQ] = useState("");
  const search = useStickerSearch(q);
  const packList = packs.data?.items ?? [];
  const current = packList.find((p) => p.id === tab);
  const pick = (s: StickerItem) => {
    const pack = packList.find((p) => p.id === s.pack_id);
    onPick(s, pack ? label(pack) : undefined);
    onClose();
  };
  return (
    <Modal visible={open} transparent animationType="slide" onRequestClose={onClose} statusBarTranslucent>
      <Pressable style={styles.scrim} onPress={onClose} accessibilityLabel={t("common.close")} />
      <View style={[styles.sheet, { paddingBottom: insets.bottom + space.sm }]}>
        <View style={styles.searchRow}>
          <Ionicons name="search" size={16} color={colors.muted} />
          <TextInput value={q} onChangeText={setQ} placeholder={t("stickers.search")} placeholderTextColor={colors.muted} style={styles.search} />
          <Pressable onPress={onClose} hitSlop={10} accessibilityLabel={t("common.close")}>
            <Ionicons name="close" size={22} color={colors.text} />
          </Pressable>
        </View>
        {q.trim() ? (
          <Grid items={search.data?.items ?? []} onPick={pick} />
        ) : (
          <>
            <FlatList
              horizontal
              data={[{ id: "recent" } as Pick<StickerPack, "id">, ...packList]}
              keyExtractor={(p) => p.id}
              style={styles.tray}
              showsHorizontalScrollIndicator={false}
              renderItem={({ item }) => {
                const on = tab === item.id;
                const pack = item as StickerPack;
                return (
                  <Pressable
                    onPress={() => setTab(item.id)}
                    style={[styles.trayItem, on && styles.trayOn]}
                    accessibilityRole="tab"
                    accessibilityState={{ selected: on }}
                    accessibilityLabel={item.id === "recent" ? t("stickers.recent") : label(pack)}
                  >
                    {item.id === "recent" ? (
                      <Ionicons name="time-outline" size={22} color={colors.text} />
                    ) : pack.tray_sticker_id ? (
                      <Image source={{ uri: stickerUrl(pack.tray_sticker_id, true), headers: sessionHeaders() }} style={styles.trayImg} contentFit="contain" />
                    ) : (
                      <Text style={styles.trayText}>{label(pack).slice(0, 2)}</Text>
                    )}
                  </Pressable>
                );
              }}
            />
            {current ? <PackGrid key={current.id} pack={current} onPick={pick} /> : <Grid items={recents.data?.items ?? []} onPick={pick} />}
          </>
        )}
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  fallback: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, marginTop: 4 },
  scrim: { flex: 1, backgroundColor: "rgba(0,0,0,0.45)" },
  sheet: { height: "55%", backgroundColor: colors.surface, borderTopLeftRadius: radius.lg, borderTopRightRadius: radius.lg, padding: space.sm, gap: space.sm },
  searchRow: { flexDirection: "row", alignItems: "center", gap: space.sm, paddingHorizontal: space.sm },
  search: { flex: 1, color: colors.text, fontFamily: fonts.body, backgroundColor: colors.surface2, borderRadius: radius.pill, paddingHorizontal: space.md, paddingVertical: 6 },
  tray: { flexGrow: 0 },
  trayItem: { width: 44, height: 44, borderRadius: radius.md, alignItems: "center", justifyContent: "center", marginRight: 4 },
  trayOn: { backgroundColor: colors.surface2 },
  trayImg: { width: 32, height: 32 },
  trayText: { color: colors.text, fontFamily: fonts.bodyBold },
  grid: { flex: 1 },
  cell: { flex: 1 / 4, aspectRatio: 1, padding: 6 },
  cellImg: { flex: 1 },
  empty: { color: colors.muted, fontFamily: fonts.body, textAlign: "center", padding: space.xl },
});
