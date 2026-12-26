/**
 * Ownership transfer (Community #ownership-transfers): the owner proposes a
 * member, the member accepts; either side can cancel while it is pending.
 * Accepting needs a recent sign-in (Community's re-auth window): when it is
 * too old, the phone offers to sign in again, like the web's step-up.
 */
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { router, Stack, useLocalSearchParams } from "expo-router";
import { useMemo, useState } from "react";
import { Alert, FlatList, StyleSheet, Text, TextInput, View } from "react-native";
import { Row, run } from "@/components/admin/common";
import { Button, ErrorRetry, Loading, Muted } from "@/components/ui";
import { shortTime, t } from "@/i18n";
import { admin, adminErrorKey, adminKeys, useProfiles } from "@/lib/admin";
import { ApiError, signOut } from "@/lib/api";
import { qk } from "@/lib/query";
import { useAuth } from "@/lib/session";
import { colors, fonts, radius, space } from "@/theme";

export default function Ownership() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const me = useAuth((s) => s.user?.id);
  const header = useQuery({ queryKey: adminKeys.header(id), queryFn: () => admin.header(id) });
  const pending = useQuery({ queryKey: adminKeys.transfer(id), queryFn: () => admin.pendingTransfer(id) });
  const isOwner = Boolean(header.data?.is_owner);
  const members = useInfiniteQuery({
    queryKey: adminKeys.members(id),
    enabled: isOwner && !pending.data,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam }) => admin.members(id, pageParam),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
  const [filter, setFilter] = useState("");
  const candidates = useMemo(
    () => (members.data?.pages.flatMap((p) => p.items) ?? []).filter((m) => m.user_id !== header.data?.owner_user_id),
    [members.data, header.data?.owner_user_id],
  );
  const p = pending.data;
  const profiles = useProfiles([header.data?.owner_user_id ?? "", p?.to_user_id ?? "", ...candidates.slice(0, 48).map((m) => m.user_id)]);
  const name = (uid: string | undefined) => (uid ? (profiles.data?.[uid]?.displayName ?? uid.slice(0, 8)) : "…");
  const keys = [adminKeys.transfer(id), adminKeys.header(id), qk.shell, qk.workspace(id)];
  const shown = candidates.filter((m) => !filter.trim() || name(m.user_id).toLowerCase().includes(filter.trim().toLowerCase()) || (m.nickname ?? "").toLowerCase().includes(filter.trim().toLowerCase()));

  const propose = (uid: string) =>
    Alert.alert(t("ownership.proposeConfirm", { name: name(uid) }), t("ownership.proposeHint"), [
      { text: t("common.cancel"), style: "cancel" },
      { text: t("ownership.propose"), onPress: () => void run(() => admin.proposeTransfer(id, uid), keys, t("ownership.proposed")) },
    ]);

  const accept = async () => {
    if (!p) return;
    try {
      await admin.acceptTransfer(p.id);
      await run(async () => undefined, keys, t("ownership.accepted"));
    } catch (err) {
      // An old sign-in: Community wants a fresh one (403 or REAUTH_REQUIRED).
      if (err instanceof ApiError && (err.code === "REAUTH_REQUIRED" || err.status === 403)) {
        Alert.alert(t("ownership.stepUpTitle"), t("ownership.stepUp"), [
          { text: t("common.cancel"), style: "cancel" },
          { text: t("ownership.signInAgain"), onPress: () => void signOut().then(() => router.replace("/login")) },
        ]);
      } else Alert.alert(t(adminErrorKey(err instanceof ApiError ? err.code : undefined)));
    }
  };

  if (header.isPending || pending.isPending) return <Loading />;
  if (header.isError || pending.isError)
    return (
      <ErrorRetry
        onRetry={() => {
          void header.refetch();
          void pending.refetch();
        }}
      />
    );

  const toMe = p && p.to_user_id === me;
  return (
    <View style={styles.flex}>
      <Stack.Screen options={{ title: t("ownership.title") }} />
      <View style={styles.pad}>
        <Text style={styles.label}>{t("ownership.currentOwner")}</Text>
        <Text style={styles.owner}>{name(header.data?.owner_user_id)}</Text>
        {p ? (
          <View style={styles.card}>
            <Text style={styles.cardTitle}>{t("ownership.pendingTo", { name: name(p.to_user_id) })}</Text>
            <Muted>{t("ownership.expires", { date: shortTime(p.expires_at) })}</Muted>
            {toMe ? <Button label={t("ownership.accept")} onPress={() => void accept()} /> : null}
            {toMe || isOwner ? <Button label={t("ownership.cancel")} variant="secondary" onPress={() => void run(() => admin.cancelTransfer(p.id), keys, t("ownership.cancelled"))} /> : null}
          </View>
        ) : null}
        {!p && !isOwner ? <Muted>{t("ownership.nothing")}</Muted> : null}
        {!p && isOwner ? (
          <>
            <Muted>{t("ownership.pickHint")}</Muted>
            <TextInput
              style={styles.input}
              value={filter}
              onChangeText={setFilter}
              placeholder={t("ownership.search")}
              placeholderTextColor={colors.muted}
              accessibilityLabel={t("ownership.search")}
            />
          </>
        ) : null}
      </View>
      {!p && isOwner ? (
        <FlatList
          data={shown}
          keyExtractor={(m) => m.user_id}
          onEndReached={() => members.hasNextPage && !members.isFetchingNextPage && void members.fetchNextPage()}
          renderItem={({ item }) => (
            <Row
              title={item.nickname || name(item.user_id)}
              avatar={{ name: name(item.user_id), seed: profiles.data?.[item.user_id]?.avatarSeed ?? null }}
              onPress={() => propose(item.user_id)}
            />
          )}
          ListEmptyComponent={members.isPending ? <Loading /> : <Muted style={styles.pad}>{t("ownership.noMembers")}</Muted>}
        />
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  pad: { padding: space.lg, gap: space.sm },
  label: { color: colors.muted, fontFamily: fonts.bodyMedium, fontSize: 13 },
  owner: { color: colors.text, fontFamily: fonts.bodyBold, fontSize: 17 },
  card: { gap: space.sm, padding: space.md, borderRadius: radius.md, borderWidth: 1, borderColor: "rgba(245,158,11,0.5)", backgroundColor: "rgba(245,158,11,0.08)", marginTop: space.sm },
  cardTitle: { color: colors.text, fontFamily: fonts.bodyBold, fontSize: 15 },
  input: { minHeight: 44, borderRadius: radius.md, borderWidth: 1, borderColor: colors.border, backgroundColor: colors.surface, color: colors.text, fontFamily: fonts.body, fontSize: 15, paddingHorizontal: space.md },
});
