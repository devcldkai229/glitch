/**
 * Admin → General → appearance: community icon, banner and topics. A picked
 * image uploads at once (presigned PUT), then the header is patched with the
 * object key; topics save on each tap. Community re-checks MANAGE_COMMUNITY.
 */
import type { CommunityHeaderDto } from "@glitch/client/api/community-types";
import { Ionicons } from "@expo/vector-icons";
import { useQuery } from "@tanstack/react-query";
import { Image } from "expo-image";
import * as ImagePicker from "expo-image-picker";
import { useState } from "react";
import { ActivityIndicator, Alert, Pressable, StyleSheet, Text, View } from "react-native";
import { CommunityIcon, iconVersion } from "@/components/community-icon";
import { t } from "@/i18n";
import { account } from "@/lib/account";
import { admin, adminKeys, uploadCommunityAsset } from "@/lib/admin";
import { BFF_URL, sessionHeaders } from "@/lib/api";
import { qk } from "@/lib/query";
import { colors, fonts, radius, space } from "@/theme";
import { run } from "./common";

const MAX_BYTES = 5 << 20; // Community's limit
const MAX_TOPICS = 3;

export function AppearanceSection({ header: h }: { header: CommunityHeaderDto }) {
  const [busy, setBusy] = useState(false);
  const topics = useQuery({ queryKey: ["topics"], queryFn: account.topics, staleTime: 60 * 60_000 });
  const keys = [adminKeys.header(h.id), qk.shell, qk.workspace(h.id)];
  const picked = h.topic_keys ?? [];
  const bannerV = iconVersion(h.banner_object_key);

  const save = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    await run(fn, keys);
    setBusy(false);
  };

  const pick = async (kind: "icon" | "banner") => {
    const r = await ImagePicker.launchImageLibraryAsync({
      mediaTypes: ["images"],
      allowsEditing: true,
      aspect: kind === "icon" ? [1, 1] : [12, 5],
      quality: 0.85,
    });
    const a = r.canceled ? undefined : r.assets[0];
    if (!a) return;
    const type = a.mimeType === "image/png" || a.mimeType === "image/webp" ? a.mimeType : "image/jpeg";
    const size = a.fileSize ?? (await (await fetch(a.uri)).blob()).size;
    if (size > MAX_BYTES) return Alert.alert(t("appearance.tooBig"));
    await save(async () => {
      const key = await uploadCommunityAsset(h.id, kind, { uri: a.uri, type, size });
      await admin.patch(h.id, { version: h.version, ...(kind === "icon" ? { icon_object_key: key } : { banner_object_key: key }) });
    });
  };

  const toggle = (key: string) => {
    const next = picked.includes(key) ? picked.filter((k) => k !== key) : [...picked, key];
    void save(() => admin.patch(h.id, { version: h.version, topic_keys: next }));
  };

  return (
    <View style={styles.wrap}>
      <Pressable onPress={() => void pick("banner")} disabled={busy} style={styles.banner} accessibilityRole="button" accessibilityLabel={t("appearance.banner")}>
        {bannerV ? (
          <Image
            source={{ uri: `${BFF_URL}/api/community-assets/${h.id}/banner?v=${bannerV}`, headers: sessionHeaders(), cacheKey: `${h.id}:banner:${bannerV}` }}
            style={StyleSheet.absoluteFill}
            contentFit="cover"
            cachePolicy="memory-disk"
          />
        ) : null}
        <View style={styles.badge}>
          {busy ? <ActivityIndicator size="small" color={colors.text} /> : <Ionicons name="image-outline" size={16} color={colors.text} />}
          <Text style={styles.badgeText}>{t("appearance.banner")}</Text>
        </View>
      </Pressable>
      <Pressable onPress={() => void pick("icon")} disabled={busy} style={styles.iconRow} accessibilityRole="button" accessibilityLabel={t("appearance.icon")}>
        <CommunityIcon id={h.id} name={h.name} version={iconVersion(h.icon_object_key)} size={64} />
        <View style={styles.flex}>
          <Text style={styles.action}>{t("appearance.icon")}</Text>
          <Text style={styles.hint}>{t("appearance.hint")}</Text>
        </View>
      </Pressable>
      <Text style={styles.label}>{t("appearance.topics", { n: picked.length, max: MAX_TOPICS })}</Text>
      <View style={styles.chips}>
        {(topics.data?.topics ?? []).map((tp) => {
          const on = picked.includes(tp.key);
          const off = busy || (!on && picked.length >= MAX_TOPICS);
          return (
            <Pressable
              key={tp.key}
              onPress={() => toggle(tp.key)}
              disabled={off}
              style={[styles.chip, on && styles.chipOn, off && !on && styles.dim]}
              accessibilityRole="checkbox"
              accessibilityState={{ checked: on, disabled: off }}
            >
              <Text style={styles.chipText}>{tp.label}</Text>
            </Pressable>
          );
        })}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  wrap: { gap: space.md, marginBottom: space.md },
  banner: { aspectRatio: 2.4, borderRadius: radius.md, overflow: "hidden", backgroundColor: colors.surface2, justifyContent: "flex-end", alignItems: "flex-end" },
  badge: { flexDirection: "row", alignItems: "center", gap: 6, margin: space.sm, paddingHorizontal: space.md, paddingVertical: 6, borderRadius: radius.pill, backgroundColor: "rgba(0,0,0,0.6)" },
  badgeText: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 13 },
  iconRow: { flexDirection: "row", alignItems: "center", gap: space.md },
  action: { color: colors.accent, fontFamily: fonts.bodyMedium, fontSize: 15 },
  hint: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, marginTop: 2 },
  label: { color: colors.muted, fontFamily: fonts.bodyMedium, fontSize: 13 },
  chips: { flexDirection: "row", flexWrap: "wrap", gap: space.sm },
  chip: { borderRadius: radius.pill, borderWidth: 1, borderColor: colors.border, paddingHorizontal: space.md, paddingVertical: 7 },
  chipOn: { borderColor: colors.accent, backgroundColor: colors.surface2 },
  chipText: { color: colors.text, fontFamily: fonts.body, fontSize: 13 },
  dim: { opacity: 0.45 },
});
