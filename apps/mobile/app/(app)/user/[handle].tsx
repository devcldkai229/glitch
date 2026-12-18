/**
 * Another person's profile card: avatar, name, bio, mutual communities, and
 * the actions Identity and Messaging allow (message, friend request/accept/
 * remove, block). A private profile shows only the basics.
 */
import { useQuery } from "@tanstack/react-query";
import { router, Stack, useIsFocused, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { Alert, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { Avatar } from "@/components/avatar";
import { DecoratedAvatar } from "@/components/decorated-avatar";
import { Nameplate, ProfileDecor } from "@/components/profile-decor";
import { Body, Button, ErrorRetry, Loading, Muted, Title } from "@/components/ui";
import { t } from "@/i18n";
import { ApiError } from "@/lib/api";
import { qk, queryClient } from "@/lib/query";
import { useAuth } from "@/lib/session";
import { social, socialKeys, type FriendRelation } from "@/lib/social";
import { colors, fonts, radius, space } from "@/theme";

export default function UserProfile() {
  const { handle } = useLocalSearchParams<{ handle: string }>();
  const me = useAuth((s) => s.user?.id);
  const p = useQuery({ queryKey: socialKeys.profile(handle), queryFn: () => social.profile(handle) });
  const uid = p.data?.id;
  const rel = useQuery({ queryKey: socialKeys.relation(uid ?? ""), queryFn: () => social.relation(uid!), enabled: !!uid && uid !== me });
  const [busy, setBusy] = useState(false);
  const focused = useIsFocused();

  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    try {
      await fn();
      void queryClient.invalidateQueries({ queryKey: ["social"] });
    } catch (err) {
      Alert.alert(err instanceof ApiError && err.status === 403 ? t("people.unavailable") : t("common.error"));
    } finally {
      setBusy(false);
    }
  };

  const message = () =>
    run(async () => {
      const dm = await social.openDM(uid!);
      void queryClient.invalidateQueries({ queryKey: qk.dms });
      router.push({ pathname: "/chat/[id]", params: { id: dm.id, kind: "dm", title: p.data?.displayName ?? handle } });
    });

  const block = () =>
    Alert.alert(t("people.blockConfirm", { name: p.data?.displayName ?? handle }), t("people.blockHint"), [
      { text: t("common.cancel"), style: "cancel" },
      { text: t("people.block"), style: "destructive", onPress: () => void run(() => social.block(uid!)).then(() => router.back()) },
    ]);

  if (p.isPending) return <Loading />;
  if (p.isError) return <ErrorRetry onRetry={() => void p.refetch()} message={t("people.notFound")} />;
  const u = p.data;
  const relation: FriendRelation = uid === me ? "SELF" : (rel.data?.relation ?? "NONE");
  const canDM = rel.data?.dm === "OK";

  return (
    <ScrollView style={styles.flex} contentContainerStyle={styles.content}>
      <Stack.Screen options={{ title: u.displayName }} />
      <ProfileDecor userId={u.id} play={focused}>
        <View style={styles.head}>
          <View style={styles.avatarPad}>
            <DecoratedAvatar userId={u.id} size={88} animate={focused}>
              <Avatar name={u.displayName} seed={u.avatarSeed} size={88} />
            </DecoratedAvatar>
          </View>
          <Nameplate userId={u.id} play={focused}>
            <Title>{u.displayName}</Title>
          </Nameplate>
          <Muted>@{u.handle}</Muted>
        </View>
      </ProfileDecor>
      {u.bio && !u.restricted ? <Body style={styles.center}>{u.bio}</Body> : null}
      {u.restricted ? <Muted style={styles.center}>{t("people.private")}</Muted> : null}

      {relation !== "SELF" ? (
        <View style={styles.actions}>
          {canDM ? <Button label={t("people.message")} onPress={() => void message()} disabled={busy} /> : null}
          {relation === "NONE" ? (
            <Button label={t("people.addFriend")} variant="secondary" onPress={() => void run(() => social.request(uid!))} disabled={busy} />
          ) : relation === "INCOMING" ? (
            <Button label={t("people.accept")} variant="secondary" onPress={() => void run(() => social.accept(uid!))} disabled={busy} />
          ) : relation === "OUTGOING" ? (
            <Button label={t("people.cancelRequest")} variant="secondary" onPress={() => void run(() => social.remove(uid!))} disabled={busy} />
          ) : (
            <Button label={t("people.unfriend")} variant="secondary" onPress={() => void run(() => social.remove(uid!))} disabled={busy} />
          )}
          <Button label={t("people.block")} variant="danger" onPress={block} disabled={busy} />
        </View>
      ) : (
        <Button label={t("profile.edit")} variant="secondary" onPress={() => router.push("/settings/profile")} />
      )}

      {u.mutual.length > 0 ? (
        <View style={styles.box}>
          <Text style={styles.heading}>{t("people.mutual").toUpperCase()}</Text>
          {u.mutual.map((c) => (
            <Pressable
              key={c.id}
              onPress={() => router.push({ pathname: "/community/[id]", params: { id: c.id, name: c.name } })}
              accessibilityRole="link"
            >
              <Body>{c.name}</Body>
            </Pressable>
          ))}
        </View>
      ) : null}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  content: { padding: space.lg, gap: space.lg, paddingBottom: space.xl * 2 },
  head: { alignItems: "center", gap: space.xs },
  avatarPad: { padding: 32 },
  center: { textAlign: "center" },
  actions: { gap: space.sm },
  box: { backgroundColor: colors.surface, borderRadius: radius.lg, padding: space.lg, gap: space.sm },
  heading: { color: colors.muted, fontFamily: fonts.bodyBold, fontSize: 11, letterSpacing: 1 },
});
