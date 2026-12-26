/**
 * Message search in one community (Search, lexical; only messages the user
 * can read). Matches are highlighted; a hit opens its channel.
 */
import { FlashList } from "@shopify/flash-list";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { router, Stack, useLocalSearchParams } from "expo-router";
import { useCallback, useEffect, useState } from "react";
import { ActivityIndicator, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { Empty, ErrorRetry, Muted } from "@/components/ui";
import { shortTime, t } from "@/i18n";
import { getWorkspace } from "@/lib/bff";
import { search, type SearchHit } from "@/lib/discover";
import { qk } from "@/lib/query";
import { colors, fonts, radius, space } from "@/theme";

export default function Search() {
  const { communityId } = useLocalSearchParams<{ communityId: string }>();
  const ws = useQuery({ queryKey: qk.workspace(communityId), queryFn: () => getWorkspace(communityId) });
  const [text, setText] = useState("");
  const [q, setQ] = useState("");
  useEffect(() => {
    const h = setTimeout(() => setQ(text.trim()), 350);
    return () => clearTimeout(h);
  }, [text]);

  const res = useInfiniteQuery({
    queryKey: ["search", communityId, q],
    queryFn: ({ pageParam }) => search.messages(communityId, q, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
    enabled: q.length >= 2,
  });
  const items = res.data?.pages.flatMap((p) => p.items) ?? [];
  const channelName = useCallback((id: string) => ws.data?.channels.find((c) => c.id === id)?.name ?? "", [ws.data]);

  const renderItem = useCallback(
    ({ item }: { item: SearchHit }) => (
      <Pressable
        onPress={() => router.push({ pathname: "/chat/[id]", params: { id: item.channel_id, kind: "channel", title: channelName(item.channel_id) } })}
        style={({ pressed }) => [styles.hit, pressed && styles.pressed]}
        accessibilityRole="link"
      >
        <View style={styles.meta}>
          <Text style={styles.channel}># {channelName(item.channel_id)}</Text>
          <Muted>{shortTime(item.created_at)}</Muted>
        </View>
        <Text style={styles.snippet} numberOfLines={4}>
          {item.snippet.map((s, i) => (
            <Text key={i} style={s.hl ? styles.hl : undefined}>
              {s.text}
            </Text>
          ))}
        </Text>
      </Pressable>
    ),
    [channelName],
  );

  return (
    <View style={styles.flex}>
      <Stack.Screen options={{ title: t("search.title") }} />
      <View style={styles.top}>
        <TextInput
          value={text}
          onChangeText={setText}
          placeholder={t("search.placeholder")}
          placeholderTextColor={colors.muted}
          style={styles.input}
          autoFocus
          returnKeyType="search"
          accessibilityLabel={t("search.placeholder")}
        />
      </View>
      {res.isError ? (
        <ErrorRetry onRetry={() => void res.refetch()} />
      ) : (
        <FlashList
          data={items}
          renderItem={renderItem}
          keyExtractor={(h) => h.message_id}
          onEndReached={() => {
            if (res.hasNextPage && !res.isFetchingNextPage) void res.fetchNextPage();
          }}
          keyboardShouldPersistTaps="handled"
          ListEmptyComponent={
            q.length < 2 ? (
              <Empty title={t("search.hint")} />
            ) : res.isPending ? (
              <ActivityIndicator color={colors.accent} style={styles.pad} />
            ) : (
              <Empty title={t("search.none")} />
            )
          }
        />
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  pad: { padding: space.xl },
  top: { padding: space.lg },
  input: {
    minHeight: 44,
    borderRadius: radius.md,
    backgroundColor: colors.surface,
    color: colors.text,
    fontFamily: fonts.body,
    fontSize: 15,
    paddingHorizontal: space.md,
  },
  hit: { paddingHorizontal: space.lg, paddingVertical: space.md, gap: 4 },
  pressed: { backgroundColor: colors.surface },
  meta: { flexDirection: "row", justifyContent: "space-between" },
  channel: { color: colors.accent, fontFamily: fonts.bodyMedium, fontSize: 13 },
  snippet: { color: colors.text, fontFamily: fonts.body, fontSize: 14, lineHeight: 20 },
  hl: { backgroundColor: "#3a3420", color: colors.mention, fontFamily: fonts.bodyBold },
});
