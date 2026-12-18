/**
 * A community's channels grouped by category, with unread markers from
 * Messaging read states and mention badges from the shell. Text and
 * announcement channels open the chat, voice channels the voice screen, live
 * channels the broadcast running in them. The header opens Catch-up and Ask AI.
 */
import { Ionicons } from "@expo/vector-icons";
import { FlashList } from "@shopify/flash-list";
import { useQuery } from "@tanstack/react-query";
import { Stack, useLocalSearchParams, useRouter } from "expo-router";
import { memo, useCallback, useEffect, useMemo } from "react";
import { Alert, Pressable, RefreshControl, StyleSheet, Text, View } from "react-native";
import type { ChannelNode } from "@glitch/client/community/types";
import { Badge, ConnectionBanner, Empty, ErrorRetry, Loading } from "@/components/ui";
import { t } from "@/i18n";
import { getShell, getWorkspace, liveBroadcasts, messaging } from "@/lib/bff";
import { admin, ADMIN_BITS, adminKeys, usePermissions } from "@/lib/admin";
import { useAuth } from "@/lib/session";
import { ApiError } from "@/lib/api";
import { discover } from "@/lib/discover";
import { onCommunityOpened } from "@/lib/fx";
import { qk, queryClient } from "@/lib/query";
import { showActionSheet } from "@/components/action-sheet";
import { useRealtime } from "@/lib/realtime-provider";
import { colors, fonts, space } from "@/theme";

type Item = { kind: "category"; id: string; name: string } | { kind: "channel"; channel: ChannelNode };

const ICON: Record<string, keyof typeof Ionicons.glyphMap> = {
  TEXT: "chatbubble-outline",
  ANNOUNCEMENT: "megaphone-outline",
  VOICE: "volume-medium-outline",
  LIVE: "radio-outline",
};

const ChannelRow = memo(function ChannelRow({
  ch,
  unread,
  mentions,
  onOpen,
}: {
  ch: ChannelNode;
  unread: boolean;
  mentions: number;
  onOpen: (ch: ChannelNode) => void;
}) {
  const openable = ch.channelType in ICON;
  return (
    <Pressable
      onPress={openable ? () => onOpen(ch) : undefined}
      style={({ pressed }) => [styles.row, pressed && openable && styles.pressed, !openable && styles.disabled]}
      accessibilityRole="button"
      accessibilityState={{ disabled: !openable }}
      accessibilityLabel={ch.name}
    >
      <Ionicons name={ICON[ch.channelType] ?? "chatbubble-outline"} size={18} color={unread ? colors.text : colors.muted} />
      <Text style={[styles.name, unread && styles.unread]} numberOfLines={1}>
        {ch.name}
      </Text>
      <Badge count={mentions} tone="mention" />
      {unread && mentions === 0 ? <View style={styles.dot} /> : null}
    </Pressable>
  );
});

export default function Community() {
  const { id, name } = useLocalSearchParams<{ id: string; name?: string }>();
  const router = useRouter();
  const conn = useRealtime();
  useEffect(() => (conn && id ? conn.followCommunity(id) : undefined), [conn, id]);
  useEffect(() => {
    if (id) onCommunityOpened(id);
  }, [id]);

  const ws = useQuery({ queryKey: qk.workspace(id), queryFn: () => getWorkspace(id) });
  const perms = usePermissions(id);
  const isAdmin = ADMIN_BITS.some((b) => perms.can(b));
  const me = useAuth((s) => s.user?.id);
  const header = useQuery({ queryKey: adminKeys.header(id), queryFn: () => admin.header(id), staleTime: 60_000 });
  // A transfer to me shows a banner; the owner sees the item in the menu.
  const transfer = useQuery({ queryKey: adminKeys.transfer(id), queryFn: () => admin.pendingTransfer(id), staleTime: 60_000, retry: false });
  const isOwner = Boolean(header.data?.is_owner);
  const offeredToMe = Boolean(me && transfer.data?.to_user_id === me);
  const channelIds = useMemo(
    () => (ws.data?.channels ?? []).filter((c) => c.state === "ACTIVE" && c.channelType !== "VOICE").map((c) => c.id),
    [ws.data],
  );
  const reads = useQuery({
    queryKey: [...qk.readStates(id), channelIds.length],
    queryFn: () => messaging.readStates(channelIds),
    enabled: channelIds.length > 0,
    select: (r) => new Set(r.items.filter((i) => i.unread > 0).map((i) => i.channel_id)),
  });
  const mentions = useQuery({
    queryKey: qk.shell,
    queryFn: getShell,
    select: (s) => s.communities?.find((c) => c.id === id)?.channelMentions ?? {},
  });

  const items = useMemo<Item[]>(() => {
    const data = ws.data;
    if (!data) return [];
    const active = data.channels.filter((c) => c.state === "ACTIVE").sort((a, b) => a.position - b.position);
    const out: Item[] = [];
    const loose = active.filter((c) => !c.categoryId);
    if (loose.length) {
      out.push({ kind: "category", id: "_", name: t("communities.uncategorized") });
      loose.forEach((c) => out.push({ kind: "channel", channel: c }));
    }
    for (const cat of [...data.categories].filter((c) => !c.archived).sort((a, b) => a.position - b.position)) {
      const inCat = active.filter((c) => c.categoryId === cat.id);
      if (!inCat.length) continue;
      out.push({ kind: "category", id: cat.id, name: cat.name });
      inCat.forEach((c) => out.push({ kind: "channel", channel: c }));
    }
    return out;
  }, [ws.data]);

  const open = useCallback(
    (ch: ChannelNode) => {
      if (ch.channelType === "VOICE") {
        router.push({ pathname: "/voice/[channelId]", params: { channelId: ch.id, title: ch.name } });
        return;
      }
      if (ch.channelType === "LIVE") {
        void liveBroadcasts(id)
          .then((r) => {
            const b = r.items.find((x) => x.channel_id === ch.id && x.state === "LIVE") ?? r.items.find((x) => x.channel_id === ch.id);
            if (b) router.push({ pathname: "/live/[broadcastId]", params: { broadcastId: b.id, title: b.title || ch.name } });
            else
              Alert.alert(ch.name, t("live.notLive"), [
                { text: t("common.close"), style: "cancel" },
                { text: t("golive.title"), onPress: () => router.push({ pathname: "/live/studio", params: { channel: ch.id } }) },
              ]);
          })
          .catch(() => Alert.alert(ch.name, t("live.failed")));
        return;
      }
      router.push({ pathname: "/chat/[id]", params: { id: ch.id, kind: "channel", title: ch.name } });
    },
    [router, id],
  );
  const more = useCallback(
    () =>
      showActionSheet({
        title: ws.data?.nav.name,
        actions: [
          ...(isAdmin
            ? [
                {
                  label: t("admin.title"),
                  icon: "settings-outline" as const,
                  onPress: () => router.push({ pathname: "/community/admin/[id]", params: { id, name: ws.data?.nav.name ?? "" } }),
                },
              ]
            : []),
          ...(isOwner || offeredToMe
            ? [
                {
                  label: t("ownership.title"),
                  icon: "key-outline" as const,
                  onPress: () => router.push({ pathname: "/community/ownership/[id]", params: { id } }),
                },
              ]
            : []),
          {
            label: t("golive.inCommunity"),
            icon: "radio-outline",
            onPress: () => router.push({ pathname: "/live/studio", params: { community: id } }),
          },
          {
            label: t("search.title"),
            icon: "search-outline",
            onPress: () => router.push({ pathname: "/search/[communityId]", params: { communityId: id } }),
          },
          {
            label: t("community.leave"),
            icon: "exit-outline",
            destructive: true,
            onPress: () =>
              Alert.alert(t("community.leaveConfirm", { name: ws.data?.nav.name ?? "" }), "", [
                { text: t("common.cancel"), style: "cancel" },
                {
                  text: t("community.leave"),
                  style: "destructive",
                  onPress: () =>
                    void discover
                      .leave(id)
                      .then(() => queryClient.invalidateQueries({ queryKey: qk.shell }))
                      .then(() => router.back())
                      .catch((err) =>
                        Alert.alert(err instanceof ApiError && err.status === 409 ? t("community.ownerCannotLeave") : t("common.error")),
                      ),
                },
              ]),
          },
        ],
      }),
    [id, router, ws.data?.nav.name, isAdmin, isOwner, offeredToMe],
  );
  const unread = reads.data;
  const ment = mentions.data;
  const renderItem = useCallback(
    ({ item }: { item: Item }) =>
      item.kind === "category" ? (
        <Text style={styles.category}>{item.name.toUpperCase()}</Text>
      ) : (
        <ChannelRow ch={item.channel} unread={unread?.has(item.channel.id) ?? false} mentions={ment?.[item.channel.id] ?? 0} onOpen={open} />
      ),
    [unread, ment, open],
  );

  return (
    <View style={styles.flex}>
      <Stack.Screen
        options={{
          title: ws.data?.nav.name ?? name ?? "",
          headerRight: () => (
            <View style={styles.actions}>
              <Pressable
                onPress={() => router.push({ pathname: "/catchup/[communityId]", params: { communityId: id } })}
                hitSlop={8}
                accessibilityRole="button"
                accessibilityLabel={t("catchup.title")}
              >
                <Ionicons name="sparkles-outline" size={22} color={colors.text} />
              </Pressable>
              <Pressable
                onPress={() => router.push({ pathname: "/ask/[communityId]", params: { communityId: id } })}
                hitSlop={8}
                accessibilityRole="button"
                accessibilityLabel={t("ask.title")}
              >
                <Ionicons name="help-circle-outline" size={24} color={colors.text} />
              </Pressable>
              <Pressable onPress={more} hitSlop={8} accessibilityRole="button" accessibilityLabel={t("community.more")}>
                <Ionicons name="ellipsis-vertical" size={20} color={colors.text} />
              </Pressable>
            </View>
          ),
        }}
      />
      <ConnectionBanner />
      {offeredToMe ? (
        <Pressable
          onPress={() => router.push({ pathname: "/community/ownership/[id]", params: { id } })}
          style={styles.offer}
          accessibilityRole="button"
        >
          <Ionicons name="key" size={16} color="#fbbf24" />
          <Text style={styles.offerText}>{t("ownership.offerBanner")}</Text>
        </Pressable>
      ) : null}
      {ws.isPending && !ws.data ? (
        <Loading />
      ) : ws.isError && !ws.data ? (
        <ErrorRetry onRetry={() => void ws.refetch()} />
      ) : (
        <FlashList
          data={items}
          renderItem={renderItem}
          keyExtractor={(i) => (i.kind === "category" ? `cat:${i.id}` : i.channel.id)}
          getItemType={(i) => i.kind}
          refreshControl={
            <RefreshControl
              refreshing={ws.isRefetching}
              onRefresh={() => {
                void ws.refetch();
                void reads.refetch();
              }}
              tintColor={colors.accent}
            />
          }
          ListEmptyComponent={<Empty title={t("communities.noChannels")} />}
        />
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  offer: { flexDirection: "row", alignItems: "center", gap: space.sm, margin: space.md, padding: space.md, borderRadius: 10, backgroundColor: "rgba(245,158,11,0.12)", borderWidth: 1, borderColor: "rgba(245,158,11,0.5)" },
  offerText: { flex: 1, color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 14 },
  category: {
    color: colors.muted,
    fontFamily: fonts.bodyBold,
    fontSize: 11,
    letterSpacing: 1,
    paddingHorizontal: space.lg,
    paddingTop: space.lg,
    paddingBottom: space.xs,
  },
  row: { flexDirection: "row", alignItems: "center", gap: space.md, paddingHorizontal: space.lg, minHeight: 48 },
  pressed: { backgroundColor: colors.surface },
  disabled: { opacity: 0.45 },
  name: { flex: 1, color: colors.muted, fontFamily: fonts.bodyMedium, fontSize: 15 },
  unread: { color: colors.text, fontFamily: fonts.bodyBold },
  actions: { flexDirection: "row", gap: space.lg, alignItems: "center" },
  dot: { width: 8, height: 8, borderRadius: 4, backgroundColor: colors.text },
});
