/**
 * Privacy and notification settings (Identity preferences). Each switch
 * saves at once with the preferences version (If-Match style in the body);
 * a conflict reloads them. Consent versions are stamped by the server.
 */
import { useQuery } from "@tanstack/react-query";
import { Stack } from "expo-router";
import { useState } from "react";
import { Alert, ScrollView, StyleSheet, Switch, Text, View } from "react-native";
import type { PreferencesDto } from "@glitch/client/api/identity-types";
import { ErrorRetry, Loading, Muted } from "@/components/ui";
import { t } from "@/i18n";
import { account } from "@/lib/account";
import { ApiError } from "@/lib/api";
import { queryClient } from "@/lib/query";
import { colors, fonts, radius, space } from "@/theme";

type Key = "allow_dm" | "allow_mentions" | "allow_discovery" | "allow_ai_features" | "allow_model_training" | "notify_push" | "notify_email";
const GROUPS: { title: string; keys: Key[] }[] = [
  { title: "settings.privacy", keys: ["allow_dm", "allow_mentions", "allow_discovery"] },
  { title: "settings.ai", keys: ["allow_ai_features", "allow_model_training"] },
  { title: "settings.notifications", keys: ["notify_push", "notify_email"] },
];

export default function Privacy() {
  const q = useQuery({ queryKey: ["preferences"], queryFn: account.preferences });
  const [saving, setSaving] = useState<Key | null>(null);

  const toggle = async (k: Key, v: boolean) => {
    const cur = q.data;
    if (!cur) return;
    setSaving(k);
    queryClient.setQueryData<PreferencesDto>(["preferences"], { ...cur, [k]: v });
    try {
      const next = await account.patchPreferences({ version: cur.version, [k]: v });
      queryClient.setQueryData(["preferences"], next);
    } catch (err) {
      queryClient.setQueryData(["preferences"], cur);
      if (err instanceof ApiError && (err.status === 409 || err.status === 412)) void q.refetch();
      else Alert.alert(t("common.error"));
    } finally {
      setSaving(null);
    }
  };

  if (q.isPending) return <Loading />;
  if (q.isError) return <ErrorRetry onRetry={() => void q.refetch()} />;

  return (
    <ScrollView style={styles.flex} contentContainerStyle={styles.container}>
      <Stack.Screen options={{ title: t("settings.title") }} />
      {GROUPS.map((g) => (
        <View key={g.title} style={styles.group}>
          <Text style={styles.heading}>{t(g.title).toUpperCase()}</Text>
          {g.keys.map((k) => (
            <View key={k} style={styles.row}>
              <View style={styles.text}>
                <Text style={styles.label}>{t(`settings.keys.${k}`)}</Text>
                <Muted>{t(`settings.hints.${k}`)}</Muted>
              </View>
              <Switch
                value={q.data[k]}
                onValueChange={(v) => void toggle(k, v)}
                disabled={saving !== null}
                trackColor={{ true: colors.accent, false: colors.border }}
                thumbColor={colors.text}
                accessibilityLabel={t(`settings.keys.${k}`)}
              />
            </View>
          ))}
        </View>
      ))}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  container: { padding: space.lg, gap: space.lg },
  group: { backgroundColor: colors.surface, borderRadius: radius.lg, paddingVertical: space.sm },
  heading: { color: colors.muted, fontFamily: fonts.bodyBold, fontSize: 11, letterSpacing: 1, paddingHorizontal: space.lg, paddingVertical: space.sm },
  row: { flexDirection: "row", alignItems: "center", gap: space.md, paddingHorizontal: space.lg, paddingVertical: space.md },
  text: { flex: 1, gap: 2 },
  label: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 15 },
});
