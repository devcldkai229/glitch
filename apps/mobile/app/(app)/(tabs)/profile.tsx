/** Me: who is signed in, edit profile, settings, push state on this phone, sign out. */
import { useQuery } from "@tanstack/react-query";
import * as Application from "expo-application";
import { router, useIsFocused } from "expo-router";
import { Alert, ScrollView, StyleSheet, Text, View } from "react-native";
import { Avatar } from "@/components/avatar";
import { DecoratedAvatar } from "@/components/decorated-avatar";
import { Nameplate, ProfileDecor } from "@/components/profile-decor";
import { Body, Button, Muted, Title } from "@/components/ui";
import { t } from "@/i18n";
import { signOut } from "@/lib/api";
import { getShell } from "@/lib/bff";
import { unregisterPush } from "@/lib/push";
import { usePushStatus } from "@/lib/push-status";
import { qk, queryClient } from "@/lib/query";
import { storage } from "@/lib/storage";
import { colors, fonts, radius, space } from "@/theme";

const PUSH_LABEL: Record<string, string> = {
  registered: "profile.pushOn",
  denied: "profile.pushDenied",
  unavailable: "profile.pushUnavailable",
  "in-use": "profile.pushInUse",
  error: "profile.pushError",
};

export default function Profile() {
  const shell = useQuery({ queryKey: qk.shell, queryFn: getShell });
  const push = usePushStatus((s) => s.status);
  const me = shell.data?.me;
  const focused = useIsFocused();

  const confirmSignOut = () =>
    Alert.alert(t("profile.signOut"), t("profile.signOutConfirm"), [
      { text: t("common.cancel"), style: "cancel" },
      {
        text: t("profile.signOut"),
        style: "destructive",
        onPress: async () => {
          await unregisterPush(); // while the session is still valid
          await signOut();
          queryClient.clear();
          storage.remove("glitch.query.v1"); // the next account starts from an empty cache
        },
      },
    ]);

  return (
    <ScrollView style={styles.flex} contentContainerStyle={styles.container}>
      <ProfileDecor userId={me?.id} play={focused}>
        <View style={styles.card}>
          <DecoratedAvatar userId={me?.id} size={64} animate={focused}>
            <Avatar name={me?.displayName ?? "?"} seed={me?.avatarSeed} size={64} />
          </DecoratedAvatar>
          <View style={styles.who}>
            <Nameplate userId={me?.id} play={focused} align="flex-start">
              <Title numberOfLines={1}>{me?.displayName ?? "…"}</Title>
            </Nameplate>
            <Muted>@{me?.handle ?? "…"}</Muted>
          </View>
        </View>
      </ProfileDecor>

      <Button label={t("profile.edit")} variant="secondary" onPress={() => router.push("/settings/profile")} />
      <Button label={t("shop.title")} variant="secondary" onPress={() => router.push("/shop")} />
      <Button label={t("studio.title")} variant="secondary" onPress={() => router.push("/studio")} />
      <Button label={t("golive.title")} variant="secondary" onPress={() => router.push("/live/studio")} />
      <Button label={t("settings.title")} variant="secondary" onPress={() => router.push("/settings/privacy")} />
      <View style={styles.item}>
        <Body>{t("profile.push")}</Body>
        <Muted>{push ? t(PUSH_LABEL[push] ?? "profile.pushError") : "…"}</Muted>
      </View>
      {shell.data?.plan ? (
        <View style={styles.item}>
          <Body>{t("profile.plan")}</Body>
          <Muted>{shell.data.plan.name}</Muted>
        </View>
      ) : null}

      <View style={styles.spacer} />
      <Button label={t("profile.signOut")} variant="danger" onPress={confirmSignOut} />
      <Text style={styles.version}>{t("profile.version", { version: Application.nativeApplicationVersion ?? "dev" })}</Text>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  container: { padding: space.lg, gap: space.md },
  card: {
    flexDirection: "row",
    alignItems: "center",
    gap: space.lg,
    padding: space.lg,
    borderRadius: radius.lg,
    backgroundColor: colors.surface,
  },
  who: { flex: 1, minWidth: 0 },
  item: {
    padding: space.lg,
    borderRadius: radius.md,
    backgroundColor: colors.surface,
    gap: 2,
  },
  spacer: { height: space.xl },
  version: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, textAlign: "center", marginTop: space.lg },
});
