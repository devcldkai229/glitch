/**
 * Explore: trending communities, search by name/description (debounced),
 * and joining with an invite code or link. A card opens the preview.
 */
import { FlashList } from "@shopify/flash-list";
import { useInfiniteQuery } from "@tanstack/react-query";
import { router, Stack } from "expo-router";
import { memo, useCallback, useEffect, useState } from "react";
import { ActivityIndicator, Alert, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { CommunityIcon } from "@/components/community-icon";
import { Empty, ErrorRetry, Muted } from "@/components/ui";
import { t } from "@/i18n";
import { ApiError } from "@/lib/api";
import { discover, inviteCode, type CommunityCard } from "@/lib/discover";
import { colors, fonts, radius, space } from "@/theme";

const Card = memo(function Card({ c }: { c: CommunityCard }) {
  return (
    <Pressable
      onPress={() => router.push({ pathname: "/explore/[id]", params: { id: c.id } })}
      style={({ pressed }) => [styles.card, pressed && styles.pressed]}
      accessibilityRole="button"
      accessibilityLabel={c.name}
    >
      <CommunityIcon id={c.id} name={c.name} version={c.icon_v} size={48} />
      <View style={styles.cardText}>
        <Text style={styles.name} numberOfLines={1}>
          {c.name}
        </Text>
        {c.description ? (
          <Text style={styles.desc} numberOfLines={2}>
            {c.description}
          </Text>
        ) : null}
        <Muted>{t("communities.members", { count: c.member_count })}</Muted>
      </View>
    </Pressable>
  );
});

export default function Explore() {
  const [text, setText] = useState("");
  const [q, setQ] = useState("");
  const [invite, setInvite] = useState("");
  const [joining, setJoining] = useState(false);

  useEffect(() => {
    const h = setTimeout(() => setQ(text.trim()), 300);
    return () => clearTimeout(h);
  }, [text]);

  const list = useInfiniteQuery({
    queryKey: ["discover", q],
    queryFn: ({ pageParam }) => discover.communities({ q, offset: pageParam }),
    initialPageParam: 0,
    getNextPageParam: (last, pages) => (last.items.length >= 30 ? pages.length * 30 : undefined),
  });
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];

  const openInvite = async () => {
    const code = inviteCode(invite);
    if (!code) return Alert.alert(t("explore.badInvite"));
    setJoining(true);
    try {
      const p = await discover.invite(code);
      router.push({ pathname: "/explore/[id]", params: { id: p.community_id, invite: code } });
      setInvite("");
    } catch (err) {
      Alert.alert(err instanceof ApiError && (err.status === 404 || err.status === 410) ? t("explore.inviteGone") : t("common.error"));
    } finally {
      setJoining(false);
    }
  };

  const renderItem = useCallback(({ item }: { item: CommunityCard }) => <Card c={item} />, []);

  return (
    <View style={styles.flex}>
      <Stack.Screen options={{ title: t("explore.title") }} />
      <View style={styles.top}>
        <TextInput
          value={text}
          onChangeText={setText}
          placeholder={t("explore.search")}
          placeholderTextColor={colors.muted}
          style={styles.input}
          returnKeyType="search"
          accessibilityLabel={t("explore.search")}
        />
        <View style={styles.inviteRow}>
          <TextInput
            value={invite}
            onChangeText={setInvite}
            placeholder={t("explore.invite")}
            placeholderTextColor={colors.muted}
            style={[styles.input, styles.flex1]}
            autoCapitalize="none"
            autoCorrect={false}
            onSubmitEditing={() => void openInvite()}
            accessibilityLabel={t("explore.invite")}
          />
          <Pressable onPress={() => void openInvite()} disabled={joining || !invite.trim()} style={styles.go} accessibilityRole="button">
            {joining ? <ActivityIndicator color={colors.bg} /> : <Text style={styles.goText}>{t("explore.open")}</Text>}
          </Pressable>
        </View>
      </View>
      {list.isError && items.length === 0 ? (
        <ErrorRetry onRetry={() => void list.refetch()} />
      ) : (
        <FlashList
          data={items}
          renderItem={renderItem}
          keyExtractor={(c) => c.id}
          onEndReached={() => {
            if (list.hasNextPage && !list.isFetchingNextPage) void list.fetchNextPage();
          }}
          ListEmptyComponent={list.isPending ? <ActivityIndicator color={colors.accent} style={styles.pad} /> : <Empty title={t("explore.none")} />}
          ListHeaderComponent={<Text style={styles.heading}>{(q ? t("explore.results") : t("explore.trending")).toUpperCase()}</Text>}
          keyboardShouldPersistTaps="handled"
        />
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  flex1: { flex: 1 },
  pad: { padding: space.xl },
  top: { padding: space.lg, gap: space.sm },
  input: {
    minHeight: 44,
    borderRadius: radius.md,
    backgroundColor: colors.surface,
    color: colors.text,
    fontFamily: fonts.body,
    fontSize: 15,
    paddingHorizontal: space.md,
  },
  inviteRow: { flexDirection: "row", gap: space.sm },
  go: { backgroundColor: colors.accent, borderRadius: radius.md, paddingHorizontal: space.lg, justifyContent: "center" },
  goText: { color: colors.bg, fontFamily: fonts.bodyBold },
  heading: { color: colors.muted, fontFamily: fonts.bodyBold, fontSize: 11, letterSpacing: 1, paddingHorizontal: space.lg, paddingBottom: space.sm },
  card: { flexDirection: "row", gap: space.md, paddingHorizontal: space.lg, paddingVertical: space.md, alignItems: "center" },
  pressed: { backgroundColor: colors.surface },
  cardText: { flex: 1, minWidth: 0, gap: 2 },
  name: { color: colors.text, fontFamily: fonts.bodyBold, fontSize: 15 },
  desc: { color: colors.muted, fontFamily: fonts.body, fontSize: 13 },
});
