/**
 * Community preview before joining: description, members, rules and the
 * public channels. Join follows the community's policy (Community decides):
 * open joins at once, approval sends a request, invite-only needs a code.
 */
import { useQuery } from "@tanstack/react-query";
import { router, Stack, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { ActivityIndicator, Alert, ScrollView, StyleSheet, Text, View } from "react-native";
import { CommunityIcon, iconVersion } from "@/components/community-icon";
import { Body, Button, ErrorRetry, Loading, Muted, Title } from "@/components/ui";
import { t } from "@/i18n";
import { ApiError } from "@/lib/api";
import { getShell } from "@/lib/bff";
import { discover } from "@/lib/discover";
import { qk, queryClient } from "@/lib/query";
import { colors, fonts, radius, space } from "@/theme";

function joinError(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === "QUOTA_EXCEEDED") return t("explore.full");
    if (err.status === 403) return err.code === "banned" ? t("explore.banned") : t("explore.notAllowed");
    if (err.status === 409) return t("explore.pending");
  }
  return t("common.error");
}

export default function Preview() {
  const { id, invite } = useLocalSearchParams<{ id: string; invite?: string }>();
  const p = useQuery({ queryKey: ["preview", id], queryFn: () => discover.preview(id) });
  const shell = useQuery({ queryKey: qk.shell, queryFn: getShell });
  const member = shell.data?.communities?.some((c) => c.id === id) ?? false;
  const [busy, setBusy] = useState(false);
  const [requested, setRequested] = useState(false);

  const openCommunity = () => router.replace({ pathname: "/community/[id]", params: { id, name: p.data?.name ?? "" } });

  const join = async () => {
    setBusy(true);
    try {
      const r = invite ? await discover.redeem(invite) : await discover.join(id);
      await queryClient.invalidateQueries({ queryKey: qk.shell });
      if (r.status === "ACTIVE") openCommunity();
      else setRequested(true);
    } catch (err) {
      Alert.alert(joinError(err));
    } finally {
      setBusy(false);
    }
  };

  if (p.isPending) return <Loading />;
  if (p.isError) return <ErrorRetry onRetry={() => void p.refetch()} message={t("explore.unavailable")} />;
  const c = p.data;
  const policy = c.join_policy;
  const canJoin = !!invite || policy === "OPEN" || policy === "APPROVAL";

  return (
    <ScrollView style={styles.flex} contentContainerStyle={styles.content}>
      <Stack.Screen options={{ title: c.name }} />
      <View style={styles.head}>
        <CommunityIcon id={c.id} name={c.name} version={iconVersion(c.icon_object_key)} size={72} />
        <View style={styles.headText}>
          <Title numberOfLines={2}>{c.name}</Title>
          <Muted>{t("communities.members", { count: c.member_count })}</Muted>
        </View>
      </View>
      {c.description ? <Body>{c.description}</Body> : null}

      {member ? (
        <Button label={t("explore.openCommunity")} onPress={openCommunity} />
      ) : requested ? (
        <Muted style={styles.note}>{t("explore.requested")}</Muted>
      ) : canJoin ? (
        <Button
          label={policy === "APPROVAL" && !invite ? t("explore.request") : t("explore.join")}
          onPress={() => void join()}
          disabled={busy}
          icon={busy ? <ActivityIndicator color={colors.bg} /> : undefined}
        />
      ) : (
        <Muted style={styles.note}>{t("explore.inviteOnly")}</Muted>
      )}

      {c.rules && c.rules.length > 0 ? (
        <View style={styles.box}>
          <Text style={styles.heading}>{t("explore.rules").toUpperCase()}</Text>
          {c.rules.map((r, i) => (
            <Body key={i}>
              {i + 1}. {r}
            </Body>
          ))}
        </View>
      ) : null}

      {c.categories.some((cat) => (cat.channels ?? []).length > 0) ? (
        <View style={styles.box}>
          <Text style={styles.heading}>{t("explore.channels").toUpperCase()}</Text>
          {c.categories.map((cat, i) => (
            <View key={cat.id ?? `c${i}`} style={styles.cat}>
              {cat.name ? <Muted>{cat.name}</Muted> : null}
              {(cat.channels ?? []).map((ch) => (
                <Body key={ch.id}># {ch.name}</Body>
              ))}
            </View>
          ))}
        </View>
      ) : null}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  content: { padding: space.lg, gap: space.lg, paddingBottom: space.xl * 2 },
  head: { flexDirection: "row", gap: space.lg, alignItems: "center" },
  headText: { flex: 1, minWidth: 0, gap: 4 },
  note: { textAlign: "center", paddingVertical: space.md },
  box: { backgroundColor: colors.surface, borderRadius: radius.lg, padding: space.lg, gap: space.sm },
  heading: { color: colors.muted, fontFamily: fonts.bodyBold, fontSize: 11, letterSpacing: 1 },
  cat: { gap: 2, marginTop: space.xs },
});
