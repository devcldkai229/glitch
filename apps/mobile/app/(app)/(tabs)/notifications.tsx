/** Notification inbox; a tap marks it read and opens its target (re-checked by the server). */
import { FlashList } from "@shopify/flash-list";
import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "expo-router";
import { memo, useCallback, useMemo } from "react";
import { Pressable, RefreshControl, StyleSheet, Text, View } from "react-native";
import type { ProfilesWire } from "@glitch/client/messaging/wire";
import { Avatar } from "@/components/avatar";
import { ConnectionBanner, Empty, ErrorRetry, Loading, Muted } from "@/components/ui";
import { shortTime, t } from "@/i18n";
import { notifications, type NotificationItem } from "@/lib/bff";
import { qk } from "@/lib/query";
import { colors, fonts, space } from "@/theme";

const Row = memo(function Row({
  n,
  actor,
  onOpen,
}: {
  n: NotificationItem;
  actor: { displayName: string; avatarSeed?: string | null } | undefined;
  onOpen: (n: NotificationItem) => void;
}) {
  const who = actor?.displayName ?? t("notifications.someone");
  const verb = t(`notifications.types.${n.type}`);
  const known = verb !== `notifications.types.${n.type}`;
  return (
    <Pressable
      onPress={() => onOpen(n)}
      style={({ pressed }) => [styles.row, !n.read && styles.unread, pressed && styles.pressed]}
      accessibilityRole="button"
    >
      <Avatar name={who} seed={actor?.avatarSeed} size={40} />
      <View style={styles.text}>
        <Text style={styles.line} numberOfLines={2}>
          <Text style={styles.who}>{n.type === "SYSTEM" ? "" : `${who} `}</Text>
          {known ? verb : (n.title ?? n.type)}
        </Text>
        {n.body_preview ? (
          <Text style={styles.preview} numberOfLines={2}>
            {n.body_preview}
          </Text>
        ) : null}
        <Muted>{shortTime(n.created_at)}</Muted>
      </View>
      {!n.read ? <View style={styles.dot} /> : null}
    </Pressable>
  );
});

export default function Notifications() {
  const router = useRouter();
  const qc = useQueryClient();
  const q = useInfiniteQuery({
    queryKey: qk.notifications,
    queryFn: ({ pageParam }) => notifications.list(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
  const { items, profiles } = useMemo(() => {
    const pages = q.data?.pages ?? [];
    return {
      items: pages.flatMap((p) => p.items),
      profiles: Object.assign({}, ...pages.map((p) => p.profiles ?? {})) as ProfilesWire,
    };
  }, [q.data]);

  const open = useCallback(
    async (n: NotificationItem) => {
      if (!n.read) {
        void notifications
          .markRead(n.id)
          .then(() => qc.invalidateQueries({ queryKey: qk.shell }))
          .catch(() => undefined);
      }
      try {
        const target = await notifications.target(n.id);
        if (target.channel_id) {
          router.push({
            pathname: "/chat/[id]",
            params: { id: target.channel_id, kind: target.community_id ? "channel" : "dm" },
          });
        }
      } catch {
        // Gone or no access any more: stay on the list.
      }
      void qc.invalidateQueries({ queryKey: qk.notifications });
    },
    [qc, router],
  );
  const renderItem = useCallback(
    ({ item }: { item: NotificationItem }) => (
      <Row n={item} actor={item.actor_user_id ? profiles[item.actor_user_id] : undefined} onOpen={open} />
    ),
    [profiles, open],
  );

  if (q.isPending && !q.data) return <Loading />;
  if (q.isError && !q.data) return <ErrorRetry onRetry={() => void q.refetch()} />;
  return (
    <View style={styles.flex}>
      <ConnectionBanner />
      <FlashList
        data={items}
        renderItem={renderItem}
        keyExtractor={(n) => n.id}
        onEndReached={() => {
          if (q.hasNextPage && !q.isFetchingNextPage) void q.fetchNextPage();
        }}
        refreshControl={<RefreshControl refreshing={q.isRefetching} onRefresh={() => void q.refetch()} tintColor={colors.accent} />}
        ListEmptyComponent={<Empty title={t("notifications.empty")} />}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  row: { flexDirection: "row", gap: space.md, paddingHorizontal: space.lg, paddingVertical: space.md, alignItems: "flex-start" },
  unread: { backgroundColor: colors.surface },
  pressed: { opacity: 0.7 },
  text: { flex: 1, minWidth: 0, gap: 2 },
  line: { color: colors.text, fontFamily: fonts.body, fontSize: 15 },
  who: { fontFamily: fonts.bodyBold },
  preview: { color: colors.muted, fontFamily: fonts.body, fontSize: 14 },
  dot: { width: 8, height: 8, borderRadius: 4, backgroundColor: colors.accent, marginTop: 6 },
});
