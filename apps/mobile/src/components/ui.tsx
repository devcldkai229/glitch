/**
 * Small shared pieces: text with the GLITCH fonts, the loading / empty /
 * error states every list has, and the connection banner.
 */
import { memo, type ReactNode } from "react";
import { ActivityIndicator, Pressable, StyleSheet, Text, View, type TextProps } from "react-native";
import { t } from "@/i18n";
import { useConnectionState } from "@/lib/realtime-provider";
import { colors, fonts, radius, space } from "@/theme";

export function Body({ style, ...p }: TextProps) {
  return <Text {...p} style={[styles.body, style]} />;
}

export function Title({ style, ...p }: TextProps) {
  return <Text accessibilityRole="header" {...p} style={[styles.title, style]} />;
}

export function Muted({ style, ...p }: TextProps) {
  return <Text {...p} style={[styles.muted, style]} />;
}

export function Loading() {
  return (
    <View style={styles.center} accessibilityLabel={t("common.loading")}>
      <ActivityIndicator color={colors.accent} />
    </View>
  );
}

export function Empty({ title, hint }: { title: string; hint?: string }) {
  return (
    <View style={styles.center}>
      <Body style={styles.centerText}>{title}</Body>
      {hint ? <Muted style={styles.centerText}>{hint}</Muted> : null}
    </View>
  );
}

export function ErrorRetry({ onRetry, message }: { onRetry: () => void; message?: string }) {
  return (
    <View style={styles.center}>
      <Body style={styles.centerText}>{message ?? t("common.error")}</Body>
      <Button label={t("common.retry")} onPress={onRetry} />
    </View>
  );
}

export function Button({
  label,
  onPress,
  disabled,
  variant = "primary",
  icon,
}: {
  label: string;
  onPress: () => void;
  disabled?: boolean;
  variant?: "primary" | "secondary" | "danger";
  icon?: ReactNode;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled: !!disabled }}
      disabled={disabled}
      onPress={onPress}
      style={({ pressed }) => [
        styles.button,
        variant === "secondary" && styles.buttonSecondary,
        variant === "danger" && styles.buttonDanger,
        (pressed || disabled) && { opacity: 0.6 },
      ]}
    >
      {icon}
      <Text style={[styles.buttonText, variant !== "primary" && { color: colors.text }]}>{label}</Text>
    </Pressable>
  );
}

export const Badge = memo(function Badge({ count, tone = "unread" }: { count: number; tone?: "unread" | "mention" }) {
  if (count <= 0) return null;
  return (
    <View style={[styles.badge, { backgroundColor: tone === "mention" ? colors.mention : colors.unread }]}>
      <Text style={styles.badgeText}>{count > 99 ? "99+" : String(count)}</Text>
    </View>
  );
});

/** A thin strip while the realtime socket is down (hidden when open or idle). */
export function ConnectionBanner() {
  const state = useConnectionState();
  if (state !== "reconnecting") return null;
  return (
    <View style={styles.banner} accessibilityLiveRegion="polite">
      <Text style={styles.bannerText}>{t("common.reconnecting")}</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  body: { color: colors.text, fontFamily: fonts.body, fontSize: 15, lineHeight: 21 },
  title: { color: colors.text, fontFamily: fonts.display, fontSize: 22 },
  muted: { color: colors.muted, fontFamily: fonts.body, fontSize: 13 },
  center: { flex: 1, alignItems: "center", justifyContent: "center", padding: space.xl, gap: space.md },
  centerText: { textAlign: "center" },
  button: {
    minHeight: 48,
    borderRadius: radius.md,
    backgroundColor: colors.accent,
    paddingHorizontal: space.lg,
    alignItems: "center",
    justifyContent: "center",
    flexDirection: "row",
    gap: space.sm,
  },
  buttonSecondary: { backgroundColor: colors.surface2, borderWidth: 1, borderColor: colors.border },
  buttonDanger: { backgroundColor: "transparent", borderWidth: 1, borderColor: colors.danger },
  buttonText: { color: colors.bg, fontFamily: fonts.bodyBold, fontSize: 15 },
  badge: { minWidth: 20, height: 20, borderRadius: 10, paddingHorizontal: 6, alignItems: "center", justifyContent: "center" },
  badgeText: { color: colors.bg, fontFamily: fonts.bodyBold, fontSize: 11 },
  banner: { backgroundColor: colors.surface2, paddingVertical: 4, alignItems: "center" },
  bannerText: { color: colors.warning, fontFamily: fonts.bodyMedium, fontSize: 12 },
});
