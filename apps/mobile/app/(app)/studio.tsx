/**
 * Studio (equip only, like web /app/profile/decorate): for each slot, pick
 * one of the owned items or none; the card at the top previews the draft and
 * Save writes it with the loadout version (a conflict reloads and asks again).
 * Designer Studio stays on the web.
 */
import { SLOT_ORDER, type CatalogItem, type Loadout, type SlotKey } from "@glitch/client/cosmetics/types";
import { router, Stack } from "expo-router";
import { useMemo, useState } from "react";
import { FlatList, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { bi, ItemThumb, LookPreview, slotLabel, useMe } from "@/components/shop-ui";
import { Button, ErrorRetry, Loading } from "@/components/ui";
import { t } from "@/i18n";
import { shopError, useCatalog, useInventory, useMyLoadout, useSetLoadout } from "@/lib/shop";
import { colors, fonts, radius, space } from "@/theme";

type Draft = Partial<Record<SlotKey, string | null>>;

export default function Studio() {
  const me = useMe();
  const catalog = useCatalog();
  const inventory = useInventory();
  const mine = useMyLoadout();
  const save = useSetLoadout();
  const [draft, setDraft] = useState<Draft>({});
  const [note, setNote] = useState<string | null>(null);

  const bySlot = useMemo(() => {
    const out = new Map<SlotKey, CatalogItem[]>();
    const owned = inventory.data ?? new Set<string>();
    for (const it of catalog.data?.items ?? []) {
      if (!owned.has(it.slug) || it.kind === "GIFT_EFFECT") continue;
      for (const s of it.slots) out.set(s, [...(out.get(s) ?? []), it]);
    }
    return out;
  }, [catalog.data, inventory.data]);

  const look = useMemo((): Loadout | null => {
    if (!me) return null;
    const slots = { ...(mine.data?.slots ?? {}) };
    const items = new Map((catalog.data?.items ?? []).map((i) => [i.slug, i]));
    for (const [slot, slug] of Object.entries(draft) as [SlotKey, string | null][]) {
      if (slug === null) delete slots[slot];
      else {
        const it = items.get(slug);
        if (it) slots[slot] = { item: it.slug, kind: it.kind, revision: it.revision, render: it.render };
      }
    }
    return { user_id: me.id, version: mine.data?.version ?? 0, slots };
  }, [me, mine.data, draft, catalog.data]);

  if (catalog.isPending || inventory.isPending || mine.isPending) return <Loading />;
  if (catalog.isError || inventory.isError || mine.isError) {
    return (
      <ErrorRetry
        onRetry={() => {
          void catalog.refetch();
          void inventory.refetch();
          void mine.refetch();
        }}
      />
    );
  }

  const dirty = Object.keys(draft).length > 0;
  const current = (slot: SlotKey) => (slot in draft ? (draft[slot] ?? null) : (mine.data?.slots[slot]?.item ?? null));
  const pick = (slot: SlotKey, slug: string | null) => {
    setNote(null);
    setDraft((d) => {
      const saved = mine.data?.slots[slot]?.item ?? null;
      const next = { ...d };
      if (slug === saved) delete next[slot];
      else next[slot] = slug;
      return next;
    });
  };
  const doSave = () =>
    save.mutate(
      { expected_version: mine.data?.version ?? 0, slots: draft },
      {
        onSuccess: () => {
          setDraft({});
          setNote(t("studio.saved"));
        },
        onError: (e) => setNote(shopError(e)),
      },
    );

  const slots = SLOT_ORDER.filter((s) => (bySlot.get(s)?.length ?? 0) > 0 || mine.data?.slots[s]);

  return (
    <View style={styles.flex}>
      <Stack.Screen options={{ title: t("studio.title") }} />
      <ScrollView contentContainerStyle={styles.content}>
        <LookPreview look={look} />
        {slots.length === 0 ? (
          <View style={styles.empty}>
            <Text style={styles.emptyText}>{t("studio.empty")}</Text>
            <Button label={t("shop.title")} onPress={() => router.push("/shop")} />
          </View>
        ) : null}
        {slots.map((slot) => {
          const items = bySlot.get(slot) ?? [];
          const chosen = current(slot);
          return (
            <View key={slot} style={styles.slot}>
              <Text style={styles.slotTitle}>
                {slotLabel(slot)}
                {slot in draft ? <Text style={styles.changed}> · {t("studio.changed")}</Text> : null}
              </Text>
              <FlatList
                horizontal
                data={[null, ...items]}
                keyExtractor={(it) => it?.slug ?? "none"}
                showsHorizontalScrollIndicator={false}
                contentContainerStyle={styles.row}
                renderItem={({ item }) => {
                  const on = (item?.slug ?? null) === chosen;
                  return (
                    <Pressable
                      onPress={() => pick(slot, item?.slug ?? null)}
                      style={[styles.choice, on && styles.choiceOn]}
                      accessibilityRole="radio"
                      accessibilityState={{ selected: on }}
                      accessibilityLabel={item ? bi(item.name) : t("studio.none")}
                    >
                      {item ? <ItemThumb item={item} size={52} /> : <Text style={styles.none}>{t("studio.none")}</Text>}
                      <Text style={styles.choiceName} numberOfLines={1}>
                        {item ? bi(item.name) : " "}
                      </Text>
                    </Pressable>
                  );
                }}
              />
            </View>
          );
        })}
      </ScrollView>
      <View style={styles.bar}>
        {note ? (
          <Text style={styles.note} accessibilityLiveRegion="polite">
            {note}
          </Text>
        ) : null}
        <View style={styles.buttons}>
          <View style={styles.grow}>
            <Button label={t("studio.reset")} variant="secondary" onPress={() => setDraft({})} disabled={!dirty || save.isPending} />
          </View>
          <View style={styles.grow}>
            <Button label={t("studio.save")} onPress={doSave} disabled={!dirty || save.isPending} />
          </View>
        </View>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  content: { padding: space.lg, gap: space.lg, paddingBottom: space.xl * 2 },
  empty: { gap: space.md, alignItems: "stretch" },
  emptyText: { color: colors.muted, fontFamily: fonts.body, textAlign: "center" },
  slot: { gap: space.sm },
  slotTitle: { color: colors.text, fontFamily: fonts.bodyBold, fontSize: 14 },
  changed: { color: colors.warning, fontFamily: fonts.body, fontSize: 12 },
  row: { gap: space.sm },
  choice: { width: 76, alignItems: "center", gap: 4, padding: 6, borderRadius: radius.md, borderWidth: 1, borderColor: "transparent" },
  choiceOn: { borderColor: colors.accent, backgroundColor: colors.surface },
  none: { width: 52, height: 52, textAlignVertical: "center", textAlign: "center", color: colors.muted, fontFamily: fonts.body, fontSize: 11, borderRadius: radius.md, borderWidth: 1, borderColor: colors.border },
  choiceName: { color: colors.text, fontFamily: fonts.body, fontSize: 11, maxWidth: 70 },
  bar: { padding: space.md, gap: space.sm, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.border, backgroundColor: colors.bg },
  note: { color: colors.text, fontFamily: fonts.body, fontSize: 13 },
  buttons: { flexDirection: "row", gap: space.sm },
  grow: { flex: 1 },
});
