/**
 * Friends: accepted, incoming and outgoing requests, adding by handle. A
 * friend opens their profile; "Message" opens the DM straight away.
 */
import { FlashList } from "@shopify/flash-list";
import { useQuery } from "@tanstack/react-query";
import { router, Stack } from "expo-router";
import { useCallback, useState } from "react";
import { ActivityIndicator, Alert, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { Avatar } from "@/components/avatar";
import { Empty, ErrorRetry, Muted } from "@/components/ui";
import { t } from "@/i18n";
import { ApiError } from "@/lib/api";
import { qk, queryClient } from "@/lib/query";
import { avatarRefOf, social, socialKeys, type FriendItem, type FriendList } from "@/lib/social";
import { colors, fonts, radius, space } from "@/theme";

const TABS: FriendList[] = ["accepted", "incoming", "outgoing"];

export default function Friends() {
  const [tab, setTab] = useState<FriendList>("accepted");
  const [handle, setHandle] = useState("");
  const [adding, setAdding] = useState(false);
  const q = useQuery({ queryKey: socialKeys.friends(tab), queryFn: () => social.friends(tab) });
  const summary = useQuery({ queryKey: socialKeys.summary, queryFn: social.summary });

  const refresh = () => void queryClient.invalidateQueries({ queryKey: ["social"] });

  const add = async () => {
    const h = handle.trim().replace(/^@/, "");
    if (!h) return;
    setAdding(true);
    try {
      const r = await social.requestByHandle(h);
      setHandle("");
      Alert.alert(t(`people.outcome.${r.outcome}`));
      refresh();
    } catch (err) {
      Alert.alert(err instanceof ApiError && (err.status === 404 || err.status === 403) ? t("people.notFound") : t("common.error"));
    } finally {
      setAdding(false);
    }
  };

  const message = useCallback(async (f: FriendItem) => {
    try {
      const dm = await social.openDM(f.user_id);
      void queryClient.invalidateQueries({ queryKey: qk.dms });
      router.push({ pathname: "/chat/[id]", params: { id: dm.id, kind: "dm", title: f.user?.display_name ?? "" } });
    } catch (err) {
      Alert.alert(err instanceof ApiError && err.status === 403 ? t("people.unavailable") : t("common.error"));
    }
  }, []);

  const act = useCallback(async (fn: () => Promise<unknown>) => {
    try {
      await fn();
      void queryClient.invalidateQueries({ queryKey: ["social"] });
    } catch {
      Alert.alert(t("common.error"));
    }
  }, []);

  const renderItem = useCallback(
    ({ item }: { item: FriendItem }) => {
      const u = item.user;
      const name = u?.display_name ?? "…";
      return (
        <Pressable
          onPress={() => u && router.push({ pathname: "/user/[handle]", params: { handle: u.handle } })}
          style={({ pressed }) => [styles.row, pressed && styles.pressed]}
          accessibilityRole="button"
          accessibilityLabel={name}
        >
          <Avatar name={name} seed={u ? avatarRefOf(u) : null} size={40} />
          <View style={styles.text}>
            <Text style={styles.name} numberOfLines={1}>
              {name}
            </Text>
            <Muted numberOfLines={1}>@{u?.handle ?? "…"}</Muted>
          </View>
          {tab === "accepted" ? (
            <Chip label={t("people.message")} onPress={() => void message(item)} />
          ) : tab === "incoming" ? (
            <>
              <Chip label={t("people.accept")} onPress={() => void act(() => social.accept(item.user_id))} primary />
              <Chip label={t("people.decline")} onPress={() => void act(() => social.remove(item.user_id))} />
            </>
          ) : (
            <Chip label={t("people.cancelRequest")} onPress={() => void act(() => social.remove(item.user_id))} />
          )}
        </Pressable>
      );
    },
    [act, message, tab],
  );

  return (
    <View style={styles.flex}>
      <Stack.Screen options={{ title: t("people.friends") }} />
      <View style={styles.addRow}>
        <TextInput
          value={handle}
          onChangeText={setHandle}
          placeholder={t("people.addByHandle")}
          placeholderTextColor={colors.muted}
          style={styles.input}
          autoCapitalize="none"
          autoCorrect={false}
          onSubmitEditing={() => void add()}
          accessibilityLabel={t("people.addByHandle")}
        />
        <Pressable onPress={() => void add()} disabled={adding || !handle.trim()} style={styles.addBtn} accessibilityRole="button">
          {adding ? <ActivityIndicator color={colors.bg} /> : <Text style={styles.addText}>{t("people.add")}</Text>}
        </Pressable>
      </View>
      <View style={styles.tabs}>
        {TABS.map((k) => {
          const n = k === "incoming" ? summary.data?.incoming : k === "outgoing" ? summary.data?.outgoing : undefined;
          return (
            <Pressable
              key={k}
              onPress={() => setTab(k)}
              style={[styles.tab, tab === k && styles.tabOn]}
              accessibilityRole="tab"
              accessibilityState={{ selected: tab === k }}
            >
              <Text style={[styles.tabText, tab === k && styles.tabTextOn]}>
                {t(`people.tabs.${k}`)}
                {n ? ` (${n})` : ""}
              </Text>
            </Pressable>
          );
        })}
      </View>
      {q.isError ? (
        <ErrorRetry onRetry={() => void q.refetch()} />
      ) : (
        <FlashList
          data={q.data?.items ?? []}
          renderItem={renderItem}
          keyExtractor={(f) => f.id}
          ListEmptyComponent={q.isPending ? <ActivityIndicator color={colors.accent} style={styles.pad} /> : <Empty title={t(`people.empty.${tab}`)} />}
          onRefresh={refresh}
          refreshing={q.isRefetching}
        />
      )}
    </View>
  );
}

function Chip({ label, onPress, primary }: { label: string; onPress: () => void; primary?: boolean }) {
  return (
    <Pressable onPress={onPress} style={[styles.chip, primary && styles.chipPrimary]} hitSlop={4} accessibilityRole="button">
      <Text style={[styles.chipText, primary && { color: colors.bg }]}>{label}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  pad: { padding: space.xl },
  addRow: { flexDirection: "row", gap: space.sm, padding: space.lg },
  input: {
    flex: 1,
    minHeight: 44,
    borderRadius: radius.md,
    backgroundColor: colors.surface,
    color: colors.text,
    fontFamily: fonts.body,
    fontSize: 15,
    paddingHorizontal: space.md,
  },
  addBtn: { backgroundColor: colors.accent, borderRadius: radius.md, paddingHorizontal: space.lg, justifyContent: "center" },
  addText: { color: colors.bg, fontFamily: fonts.bodyBold },
  tabs: { flexDirection: "row", paddingHorizontal: space.lg, gap: space.sm, paddingBottom: space.sm },
  tab: { paddingHorizontal: space.md, paddingVertical: 6, borderRadius: radius.pill, backgroundColor: colors.surface },
  tabOn: { backgroundColor: colors.accent },
  tabText: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 13 },
  tabTextOn: { color: colors.bg },
  row: { flexDirection: "row", alignItems: "center", gap: space.md, paddingHorizontal: space.lg, paddingVertical: space.sm },
  pressed: { backgroundColor: colors.surface },
  text: { flex: 1, minWidth: 0 },
  name: { color: colors.text, fontFamily: fonts.bodyBold, fontSize: 15 },
  chip: { borderWidth: 1, borderColor: colors.border, borderRadius: radius.pill, paddingHorizontal: space.md, paddingVertical: 5 },
  chipPrimary: { backgroundColor: colors.accent, borderColor: colors.accent },
  chipText: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 12 },
});
