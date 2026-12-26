/** My communities (app shell aggregate), with mention badges. */
import { FlashList } from "@shopify/flash-list";
import { useQuery } from "@tanstack/react-query";
import { useRouter } from "expo-router";
import { memo, useCallback } from "react";
import { Pressable, RefreshControl, StyleSheet, Text, View } from "react-native";
import { CommunityIcon, iconVersion } from "@/components/community-icon";
import { Badge, ConnectionBanner, Empty, ErrorRetry, Loading, Muted } from "@/components/ui";
import { t } from "@/i18n";
import { getShell, type ShellCommunity } from "@/lib/bff";
import { qk } from "@/lib/query";
import { colors, fonts, space } from "@/theme";

const CommunityRow = memo(function CommunityRow({ c, onOpen }: { c: ShellCommunity; onOpen: (c: ShellCommunity) => void }) {
  return (
    <Pressable
      onPress={() => onOpen(c)}
      style={({ pressed }) => [styles.row, pressed && styles.pressed]}
      accessibilityRole="button"
      accessibilityLabel={c.name}
    >
      <CommunityIcon id={c.id} name={c.name} version={iconVersion(c.iconObjectKey)} />
      <View style={styles.text}>
        <Text style={styles.name} numberOfLines={1}>
          {c.name}
        </Text>
        <Muted>{t("communities.members", { count: c.memberCount })}</Muted>
      </View>
      <Badge count={c.mentions} tone="mention" />
    </Pressable>
  );
});

export default function Communities() {
  const router = useRouter();
  const q = useQuery({ queryKey: qk.shell, queryFn: getShell });
  const list = q.data?.communities ?? [];
  const open = useCallback(
    (c: ShellCommunity) => router.push({ pathname: "/community/[id]", params: { id: c.id, name: c.name } }),
    [router],
  );
  const renderItem = useCallback(({ item }: { item: ShellCommunity }) => <CommunityRow c={item} onOpen={open} />, [open]);

  if (q.isPending && !q.data) return <Loading />;
  if (q.isError && !q.data) return <ErrorRetry onRetry={() => void q.refetch()} />;
  return (
    <View style={styles.flex}>
      <ConnectionBanner />
      <FlashList
        data={list}
        renderItem={renderItem}
        keyExtractor={(c) => c.id}
        refreshControl={<RefreshControl refreshing={q.isRefetching} onRefresh={() => void q.refetch()} tintColor={colors.accent} />}
        ListEmptyComponent={<Empty title={t("communities.empty")} hint={t("communities.emptyHint")} />}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  row: { flexDirection: "row", alignItems: "center", gap: space.md, paddingHorizontal: space.lg, paddingVertical: space.md },
  pressed: { backgroundColor: colors.surface },
  text: { flex: 1, minWidth: 0 },
  name: { color: colors.text, fontFamily: fonts.bodyBold, fontSize: 16 },
});
