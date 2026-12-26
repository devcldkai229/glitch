/**
 * Shop (GL-ADR-034/057): packs of profile cosmetics, free or priced in Coins,
 * then items sold on their own. A pack opens its page (preview on the
 * viewer's card, claim or buy, wear). Coins are spent here, never bought.
 */
import { Ionicons } from "@expo/vector-icons";
import type { CatalogItem } from "@glitch/client/cosmetics/types";
import { router, Stack } from "expo-router";
import { memo, useMemo } from "react";
import { Alert, FlatList, Pressable, StyleSheet, Text, View } from "react-native";
import { bi, ItemThumb, slotLabel } from "@/components/shop-ui";
import { ErrorRetry, Loading } from "@/components/ui";
import { t } from "@/i18n";
import { useWallet } from "@/lib/live";
import { isPriced, packsOf, shopError, useCatalog, useClaim, useInventory, useMyLoadout, useSetLoadout, type Pack } from "@/lib/shop";
import { colors, fonts, radius, space } from "@/theme";

const PackCard = memo(function PackCard({ pack, owned }: { pack: Pack; owned: Set<string> }) {
  const allOwned = pack.items.every((i) => owned.has(i.slug));
  const priced = isPriced(pack.set);
  return (
    <Pressable
      style={styles.card}
      onPress={() => router.push({ pathname: "/shop/[slug]", params: { slug: pack.set.slug } })}
      accessibilityRole="button"
      accessibilityLabel={bi(pack.set.name)}
    >
      <View style={styles.thumbs}>
        {pack.items.slice(0, 4).map((it) => (
          <ItemThumb key={it.slug} item={it} size={48} />
        ))}
      </View>
      <View style={styles.cardText}>
        <Text style={styles.cardTitle} numberOfLines={1}>
          {bi(pack.set.name)}
        </Text>
        <Text style={styles.cardMeta}>{t("shop.items", { count: pack.items.length })}</Text>
      </View>
      {allOwned ? (
        <Text style={styles.owned}>{t("shop.owned")}</Text>
      ) : priced ? (
        <Text style={styles.price}>{t("shop.coins", { n: (pack.set.price_coins ?? 0).toLocaleString() })}</Text>
      ) : pack.set.acquire?.type === "PRICE" ? (
        <Text style={styles.soon}>{t("shop.comingSoon")}</Text>
      ) : (
        <Text style={styles.free}>{t("shop.free")}</Text>
      )}
    </Pressable>
  );
});

function Single({ item, owned, busy, onClaim, onEquip }: { item: CatalogItem; owned: boolean; busy: boolean; onClaim: () => void; onEquip: () => void }) {
  return (
    <View style={styles.single}>
      <ItemThumb item={item} />
      <View style={styles.cardText}>
        <Text style={styles.cardTitle} numberOfLines={1}>
          {bi(item.name)}
        </Text>
        <Text style={styles.cardMeta}>{slotLabel(item.slots[0])}</Text>
      </View>
      {owned ? (
        <Pressable style={styles.small} onPress={onEquip} disabled={busy} accessibilityRole="button">
          <Text style={styles.smallText}>{t("shop.equip")}</Text>
        </Pressable>
      ) : item.acquire.type === "LAUNCH_GIFT" ? (
        <Pressable style={[styles.small, styles.smallPrimary]} onPress={onClaim} disabled={busy} accessibilityRole="button">
          <Text style={[styles.smallText, styles.smallPrimaryText]}>{t("shop.claim")}</Text>
        </Pressable>
      ) : (
        <Text style={styles.cardMeta}>{t("shop.inPacks")}</Text>
      )}
    </View>
  );
}

export default function Shop() {
  const catalog = useCatalog();
  const inventory = useInventory();
  const mine = useMyLoadout();
  const wallet = useWallet();
  const claim = useClaim();
  const setLoadout = useSetLoadout();
  const owned = useMemo(() => inventory.data ?? new Set<string>(), [inventory.data]);
  const { packs, singles } = useMemo(() => {
    const c = catalog.data;
    if (!c) return { packs: [] as Pack[], singles: [] as CatalogItem[] };
    const packs = packsOf(c);
    const inPack = new Set(packs.flatMap((p) => p.items.map((i) => i.slug)));
    return { packs, singles: c.items.filter((i) => !inPack.has(i.slug) && i.kind !== "GIFT_EFFECT" && i.status === "PUBLISHED") };
  }, [catalog.data]);
  const busy = claim.isPending || setLoadout.isPending;

  if (catalog.isPending) return <Loading />;
  if (catalog.isError) return <ErrorRetry onRetry={() => void catalog.refetch()} />;

  const rows: ({ kind: "pack"; pack: Pack } | { kind: "head"; title: string } | { kind: "single"; item: CatalogItem })[] = [
    ...packs.map((pack) => ({ kind: "pack" as const, pack })),
    ...(singles.length ? [{ kind: "head" as const, title: t("shop.singles") }] : []),
    ...singles.map((item) => ({ kind: "single" as const, item })),
  ];

  return (
    <View style={styles.flex}>
      <Stack.Screen
        options={{
          title: t("shop.title"),
          headerRight: () => (
            <Pressable onPress={() => router.push("/studio")} hitSlop={10} accessibilityRole="button" accessibilityLabel={t("studio.title")}>
              <Ionicons name="color-palette-outline" size={22} color={colors.text} />
            </Pressable>
          ),
        }}
      />
      <FlatList
        data={rows}
        keyExtractor={(r, i) => (r.kind === "pack" ? `p:${r.pack.set.slug}` : r.kind === "single" ? `s:${r.item.slug}` : `h:${i}`)}
        contentContainerStyle={styles.list}
        ListHeaderComponent={
          <View style={styles.wallet}>
            <Ionicons name="logo-bitcoin" size={16} color="#facc15" />
            <Text style={styles.walletText}>{wallet.data ? t("shop.coins", { n: wallet.data.balance.toLocaleString() }) : "…"}</Text>
            <Text style={styles.walletHint}>{t("shop.topupOnWeb")}</Text>
          </View>
        }
        renderItem={({ item: r }) =>
          r.kind === "pack" ? (
            <PackCard pack={r.pack} owned={owned} />
          ) : r.kind === "head" ? (
            <Text style={styles.head}>{r.title}</Text>
          ) : (
            <Single
              item={r.item}
              owned={owned.has(r.item.slug)}
              busy={busy}
              onClaim={() =>
                claim.mutate(
                  { items: [r.item.slug] },
                  {
                    onSuccess: (res) => Alert.alert(res.granted.length ? t("shop.claimed", { name: bi(r.item.name) }) : t("shop.alreadyOwned")),
                    onError: (e) => Alert.alert(shopError(e)),
                  },
                )
              }
              onEquip={() => {
                const slot = r.item.slots[0];
                if (!slot) return;
                setLoadout.mutate(
                  { expected_version: mine.data?.version ?? 0, slots: { [slot]: r.item.slug } },
                  { onSuccess: () => Alert.alert(t("shop.equipped", { name: bi(r.item.name) })), onError: (e) => Alert.alert(shopError(e)) },
                );
              }}
            />
          )
        }
      />
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  list: { padding: space.lg, gap: space.md },
  wallet: { flexDirection: "row", alignItems: "center", flexWrap: "wrap", gap: 6, marginBottom: space.sm },
  walletText: { color: colors.text, fontFamily: fonts.bodyBold },
  walletHint: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, flexBasis: "100%" },
  card: { backgroundColor: colors.surface, borderRadius: radius.lg, padding: space.md, gap: space.sm, borderWidth: StyleSheet.hairlineWidth, borderColor: colors.border },
  thumbs: { flexDirection: "row", gap: space.sm },
  cardText: { flex: 1, gap: 2 },
  cardTitle: { color: colors.text, fontFamily: fonts.bodyBold, fontSize: 15 },
  cardMeta: { color: colors.muted, fontFamily: fonts.body, fontSize: 12 },
  owned: { color: colors.muted, fontFamily: fonts.bodyMedium, fontSize: 13 },
  price: { color: "#fde68a", fontFamily: fonts.bodyBold, fontSize: 14 },
  free: { color: "#6ee7b7", fontFamily: fonts.bodyBold, fontSize: 14 },
  soon: { color: colors.muted, fontFamily: fonts.body, fontSize: 13 },
  head: { color: colors.text, fontFamily: fonts.display, fontSize: 16, marginTop: space.md },
  single: { flexDirection: "row", alignItems: "center", gap: space.md, backgroundColor: colors.surface, borderRadius: radius.md, padding: space.sm },
  small: { borderRadius: radius.pill, borderWidth: 1, borderColor: colors.border, paddingHorizontal: 12, paddingVertical: 6 },
  smallText: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 13 },
  smallPrimary: { backgroundColor: colors.accent, borderColor: colors.accent },
  smallPrimaryText: { color: colors.bg },
});
