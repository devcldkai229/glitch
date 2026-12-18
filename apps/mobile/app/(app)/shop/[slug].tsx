/**
 * One pack: the look previewed on the viewer's own card, its items (tap one
 * to preview just that item), and one action: claim and wear (free), buy with
 * Coins then wear (priced), or wear (owned). A purchase keeps one
 * Idempotency-Key per intent and reuses it after a lost answer, so it is
 * never charged twice. No top-up in the app.
 */
import type { CatalogItem } from "@glitch/client/cosmetics/types";
import { intentKey, outcomeOf, retireKey } from "@glitch/client/payments/idempotency";
import { Stack, useLocalSearchParams } from "expo-router";
import { useMemo, useState } from "react";
import { ActivityIndicator, Alert, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { bi, ItemThumb, LookPreview, rarityLabel, slotLabel, useMe } from "@/components/shop-ui";
import { Button, ErrorRetry, Loading } from "@/components/ui";
import { t } from "@/i18n";
import { ApiError } from "@/lib/api";
import { memoryKeyStore, useWallet } from "@/lib/live";
import { isPriced, packsOf, previewLoadout, shopError, useApplySet, useBuyPack, useCatalog, useClaim, useInventory, useMyLoadout } from "@/lib/shop";
import { colors, fonts, radius, space } from "@/theme";

export default function PackPage() {
  const { slug } = useLocalSearchParams<{ slug: string }>();
  const me = useMe();
  const catalog = useCatalog();
  const inventory = useInventory();
  const mine = useMyLoadout();
  const wallet = useWallet();
  const claim = useClaim();
  const applySet = useApplySet();
  const buy = useBuyPack();
  const [focus, setFocus] = useState<CatalogItem | null>(null);
  const [note, setNote] = useState<string | null>(null);

  const pack = useMemo(() => (catalog.data ? packsOf(catalog.data).find((p) => p.set.slug === slug) : undefined), [catalog.data, slug]);
  const look = useMemo(
    () => (me && pack ? previewLoadout(mine.data, me.id, focus ? [focus] : pack.items) : null),
    [me, pack, mine.data, focus],
  );

  if (catalog.isPending) return <Loading />;
  if (catalog.isError || !pack) return <ErrorRetry onRetry={() => void catalog.refetch()} />;

  const owned = inventory.data ?? new Set<string>();
  const allOwned = pack.items.every((i) => owned.has(i.slug));
  const priced = isPriced(pack.set);
  const coins = pack.set.price_coins ?? 0;
  const balance = wallet.data?.balance ?? null;
  const short = priced && !allOwned && balance !== null && balance < coins;
  const busy = claim.isPending || applySet.isPending || buy.isPending;
  const name = bi(pack.set.name);
  const scope = `pack:${pack.set.slug}`;

  const wear = async (claimFirst: boolean) => {
    setNote(null);
    try {
      if (claimFirst) await claim.mutateAsync({ set: pack.set.slug });
      await applySet.mutateAsync({ set: pack.set.slug, expected_version: mine.data?.version ?? 0 });
      setNote(t("shop.setApplied", { name }));
    } catch (e) {
      setNote(shopError(e));
    }
  };

  const purchase = async () => {
    setNote(null);
    try {
      const o = await buy.mutateAsync({ pack: pack.set.slug, key: intentKey(memoryKeyStore, scope, "") });
      if (o.state !== "PENDING" && o.state !== "PAID") retireKey(memoryKeyStore, scope);
      if (o.state === "COMPLETED") {
        await wear(false);
        setNote(t("shop.bought", { name }));
      } else if (o.failure_code === "INSUFFICIENT_COINS") setNote(t("shop.short"));
      else if (o.state === "REFUNDED") setNote(t("shop.refunded"));
      else setNote(t("shop.pending"));
    } catch (e) {
      if (outcomeOf(e) === "final") retireKey(memoryKeyStore, scope);
      const code = e instanceof ApiError ? e.code : "";
      setNote(code === "already_owned" ? t("shop.alreadyOwned") : code === "not_for_sale" ? t("shop.notForSale") : t("shop.buyFailed"));
    }
  };

  const confirmBuy = () =>
    Alert.alert(t("shop.buyConfirmTitle", { name }), t("shop.buyConfirm", { n: coins.toLocaleString(), left: ((balance ?? 0) - coins).toLocaleString() }), [
      { text: t("common.cancel"), style: "cancel" },
      { text: t("shop.buy"), onPress: () => void purchase() },
    ]);

  return (
    <ScrollView style={styles.flex} contentContainerStyle={styles.content}>
      <Stack.Screen options={{ title: name }} />
      <LookPreview look={look} />
      <Text style={styles.hint}>{focus ? t("shop.previewOne", { name: bi(focus.name) }) : t("shop.previewAll")}</Text>

      <View style={styles.items}>
        {pack.items.map((it) => {
          const on = focus?.slug === it.slug;
          return (
            <Pressable
              key={it.slug}
              style={[styles.item, on && styles.itemOn]}
              onPress={() => setFocus(on ? null : it)}
              accessibilityRole="button"
              accessibilityState={{ selected: on }}
            >
              <ItemThumb item={it} />
              <View style={styles.itemText}>
                <Text style={styles.itemName} numberOfLines={1}>
                  {bi(it.name)}
                </Text>
                <Text style={styles.itemMeta}>
                  {slotLabel(it.slots[0])} · {rarityLabel(it.rarity)}
                  {owned.has(it.slug) ? ` · ${t("shop.owned")}` : ""}
                </Text>
              </View>
            </Pressable>
          );
        })}
      </View>

      <View style={styles.action}>
        {priced && !allOwned ? (
          <>
            <Text style={styles.price}>{t("shop.coins", { n: coins.toLocaleString() })}</Text>
            <Text style={styles.balance}>{balance === null ? "…" : t("shop.balance", { n: balance.toLocaleString() })}</Text>
            <Button label={t("shop.buyFor", { n: coins.toLocaleString() })} onPress={confirmBuy} disabled={busy || short || balance === null} />
            <Text style={styles.web}>{short ? t("shop.short") : t("shop.topupOnWeb")}</Text>
          </>
        ) : pack.set.acquire?.type === "PRICE" && !allOwned ? (
          <Text style={styles.web}>{t("shop.comingSoon")}</Text>
        ) : (
          <Button label={allOwned ? t("shop.applySet") : t("shop.claimSet")} onPress={() => void wear(!allOwned)} disabled={busy} />
        )}
        {busy ? <ActivityIndicator color={colors.accent} /> : null}
        {note ? (
          <Text style={styles.note} accessibilityLiveRegion="polite">
            {note}
          </Text>
        ) : null}
      </View>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  content: { padding: space.lg, gap: space.md },
  hint: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, textAlign: "center" },
  items: { gap: space.sm },
  item: { flexDirection: "row", alignItems: "center", gap: space.md, padding: space.sm, borderRadius: radius.md, backgroundColor: colors.surface, borderWidth: 1, borderColor: "transparent" },
  itemOn: { borderColor: colors.accent },
  itemText: { flex: 1, gap: 2 },
  itemName: { color: colors.text, fontFamily: fonts.bodyBold, fontSize: 14 },
  itemMeta: { color: colors.muted, fontFamily: fonts.body, fontSize: 12 },
  action: { gap: space.sm, marginTop: space.sm },
  price: { color: "#fde68a", fontFamily: fonts.display, fontSize: 20 },
  balance: { color: colors.muted, fontFamily: fonts.body, fontSize: 13 },
  web: { color: colors.muted, fontFamily: fonts.body, fontSize: 12 },
  note: { color: colors.text, fontFamily: fonts.body, fontSize: 13 },
});
