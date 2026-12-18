/** Rows, headers and the error-reporting runner shared by the admin tabs. */
import { Ionicons } from "@expo/vector-icons";
import type { QueryKey } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { Alert, Pressable, StyleSheet, Text, View } from "react-native";
import { Avatar } from "@/components/avatar";
import { t } from "@/i18n";
import { adminErrorKey } from "@/lib/admin";
import { ApiError } from "@/lib/api";
import { queryClient } from "@/lib/query";
import { colors, fonts, radius, space } from "@/theme";

/** Runs a Community call, refreshes `keys` after it, and reports failures. */
export async function run(fn: () => Promise<unknown>, keys: QueryKey[] = [], done?: string): Promise<boolean> {
  try {
    await fn();
    await Promise.all(keys.map((k) => queryClient.invalidateQueries({ queryKey: k })));
    if (done) Alert.alert(done);
    return true;
  } catch (err) {
    const code = err instanceof ApiError ? err.code : undefined;
    // A stale version: refresh so the next attempt uses the current one.
    if (code === "VERSION_CONFLICT") await Promise.all(keys.map((k) => queryClient.invalidateQueries({ queryKey: k })));
    Alert.alert(t(adminErrorKey(code)));
    return false;
  }
}

export function confirm(title: string, action: string, onYes: () => void, message = "") {
  Alert.alert(title, message, [
    { text: t("common.cancel"), style: "cancel" },
    { text: action, style: "destructive", onPress: onYes },
  ]);
}

export function SectionHeader({ title, action }: { title: string; action?: { label: string; icon: keyof typeof Ionicons.glyphMap; onPress: () => void } }) {
  return (
    <View style={styles.header}>
      <Text style={styles.headerText}>{title.toUpperCase()}</Text>
      {action ? (
        <Pressable onPress={action.onPress} style={styles.headerAction} accessibilityRole="button" accessibilityLabel={action.label} hitSlop={8}>
          <Ionicons name={action.icon} size={16} color={colors.accent} />
          <Text style={styles.headerActionText}>{action.label}</Text>
        </Pressable>
      ) : null}
    </View>
  );
}

export function Row({
  title,
  subtitle,
  icon,
  avatar,
  onPress,
  onLongPress,
  right,
}: {
  title: string;
  subtitle?: string;
  icon?: keyof typeof Ionicons.glyphMap;
  avatar?: { name: string; seed?: string | null };
  onPress?: () => void;
  onLongPress?: () => void;
  right?: ReactNode;
}) {
  return (
    <Pressable
      onPress={onPress}
      onLongPress={onLongPress}
      disabled={!onPress && !onLongPress}
      style={({ pressed }) => [styles.row, pressed && styles.pressed]}
      accessibilityRole={onPress ? "button" : undefined}
      accessibilityLabel={title}
    >
      {avatar ? <Avatar name={avatar.name} seed={avatar.seed ?? null} size={36} /> : null}
      {icon ? <Ionicons name={icon} size={18} color={colors.muted} /> : null}
      <View style={styles.flex}>
        <Text style={styles.title} numberOfLines={1}>
          {title}
        </Text>
        {subtitle ? (
          <Text style={styles.subtitle} numberOfLines={1}>
            {subtitle}
          </Text>
        ) : null}
      </View>
      {right}
    </Pressable>
  );
}

export function SmallButton({ label, onPress, tone = "default" }: { label: string; onPress: () => void; tone?: "default" | "danger" | "accent" }) {
  return (
    <Pressable
      onPress={onPress}
      style={({ pressed }) => [styles.small, tone === "accent" && styles.smallAccent, pressed && { opacity: 0.6 }]}
      accessibilityRole="button"
      hitSlop={4}
    >
      <Text style={[styles.smallText, tone === "danger" && { color: colors.danger }, tone === "accent" && { color: colors.bg }]}>{label}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  header: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", paddingHorizontal: space.lg, paddingTop: space.lg, paddingBottom: space.xs },
  headerText: { color: colors.muted, fontFamily: fonts.bodyBold, fontSize: 12, letterSpacing: 0.5 },
  headerAction: { flexDirection: "row", alignItems: "center", gap: 4 },
  headerActionText: { color: colors.accent, fontFamily: fonts.bodyMedium, fontSize: 13 },
  row: { flexDirection: "row", alignItems: "center", gap: space.md, paddingHorizontal: space.lg, minHeight: 52, paddingVertical: space.sm },
  pressed: { backgroundColor: colors.surface },
  title: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 15 },
  subtitle: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, marginTop: 1 },
  small: { paddingHorizontal: space.md, paddingVertical: 6, borderRadius: radius.pill, backgroundColor: colors.surface2 },
  smallAccent: { backgroundColor: colors.accent },
  smallText: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 13 },
});
