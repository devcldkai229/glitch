/** DM inbox (Messaging /v1/dms through the BFF, which adds peer profiles). */
import { FlashList } from "@shopify/flash-list";
import { useInfiniteQuery } from "@tanstack/react-query";
import { useRouter } from "expo-router";
import { memo, useCallback, useMemo } from "react";
import { Pressable, RefreshControl, StyleSheet, Text, View } from "react-native";
import { Avatar } from "@/components/avatar";
import { Badge, ConnectionBanner, Empty, ErrorRetry, Loading, Muted } from "@/components/ui";
import { shortTime, t } from "@/i18n";
import { dms, type DMProfile, type DMWire } from "@/lib/bff";
import { qk } from "@/lib/query";
import { useAuth } from "@/lib/session";
import { colors, fonts, space } from "@/theme";

function preview(dm: DMWire, me: string | undefined): string {
  const m = dm.last_message;
  if (!m) return "";
  if (m.deleted) return t("dms.deleted");
  const text = m.body || (m.sticker_name ? t("chat.sticker", { name: m.sticker_name }) : m.has_files ? t("dms.files") : "");
  return m.author_id && m.author_id === me ? t("dms.you", { text }) : text;
}

const DMRow = memo(function DMRow({
  dm,
  peer,
  me,
  onOpen,
}: {
  dm: DMWire;
  peer: DMProfile | undefined;
  me: string | undefined;
  onOpen: (dm: DMWire, name: string) => void;
}) {
  const name = peer?.displayName ?? "…";
  return (
    <Pressable
      onPress={() => onOpen(dm, name)}
      style={({ pressed }) => [styles.row, pressed && styles.pressed]}
      accessibilityRole="button"
      accessibilityLabel={name}
    >
      <Avatar name={name} seed={peer?.avatarSeed} size={44} />
      <View style={styles.text}>
        <View style={styles.top}>
          <Text style={[styles.name, dm.unread > 0 && styles.bold]} numberOfLines={1}>
            {name}
          </Text>
          {dm.last_message ? <Muted>{shortTime(dm.last_message.at)}</Muted> : null}
        </View>
        <Text style={[styles.preview, dm.unread > 0 && styles.previewUnread]} numberOfLines={1}>
          {preview(dm, me)}
        </Text>
      </View>
      <Badge count={dm.unread} />
    </Pressable>
  );
});

export default function Messages() {
  const router = useRouter();
  const me = useAuth((s) => s.user?.id);
  const q = useInfiniteQuery({
    queryKey: qk.dms,
    queryFn: ({ pageParam }) => dms.list(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
  const { items, profiles } = useMemo(() => {
    const pages = q.data?.pages ?? [];
    return {
      items: pages.flatMap((p) => p.items),
      profiles: Object.assign({}, ...pages.map((p) => p.profiles ?? {})) as Record<string, DMProfile>,
    };
  }, [q.data]);
  const open = useCallback(
    (dm: DMWire, name: string) => router.push({ pathname: "/chat/[id]", params: { id: dm.id, kind: "dm", title: name } }),
    [router],
  );
  const renderItem = useCallback(
    ({ item }: { item: DMWire }) => <DMRow dm={item} peer={profiles[item.peer_user_id]} me={me} onOpen={open} />,
    [profiles, me, open],
  );

  if (q.isPending && !q.data) return <Loading />;
  if (q.isError && !q.data) return <ErrorRetry onRetry={() => void q.refetch()} />;
  return (
    <View style={styles.flex}>
      <ConnectionBanner />
      <FlashList
        data={items}
        renderItem={renderItem}
        keyExtractor={(d) => d.id}
        onEndReached={() => {
          if (q.hasNextPage && !q.isFetchingNextPage) void q.fetchNextPage();
        }}
        refreshControl={<RefreshControl refreshing={q.isRefetching} onRefresh={() => void q.refetch()} tintColor={colors.accent} />}
        ListEmptyComponent={<Empty title={t("dms.empty")} hint={t("dms.emptyHint")} />}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  row: { flexDirection: "row", alignItems: "center", gap: space.md, paddingHorizontal: space.lg, paddingVertical: space.md },
  pressed: { backgroundColor: colors.surface },
  text: { flex: 1, minWidth: 0, gap: 2 },
  top: { flexDirection: "row", justifyContent: "space-between", gap: space.sm },
  name: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 16, flexShrink: 1 },
  bold: { fontFamily: fonts.bodyBold },
  preview: { color: colors.muted, fontFamily: fonts.body, fontSize: 14 },
  previewUnread: { color: colors.text },
});
