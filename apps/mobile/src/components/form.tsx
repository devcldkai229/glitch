/** Labelled inputs and the scroll container shared by the account screens. */
import type { ReactNode } from "react";
import { StyleSheet, Text, TextInput, type TextInputProps } from "react-native";
import { KeyboardAwareScrollView } from "react-native-keyboard-controller";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { colors, fonts, radius, space } from "@/theme";

export function Field({ label, hint, ...p }: TextInputProps & { label: string; hint?: string }) {
  return (
    <>
      <Text style={styles.label}>{label}</Text>
      <TextInput placeholderTextColor={colors.muted} style={[styles.input, p.multiline && styles.multi]} accessibilityLabel={label} {...p} />
      {hint ? <Text style={styles.hint}>{hint}</Text> : null}
    </>
  );
}

export function FormError({ text }: { text: string | null }) {
  return text ? (
    <Text style={styles.error} accessibilityLiveRegion="assertive">
      {text}
    </Text>
  ) : null;
}

export function FormLink({ label, onPress }: { label: string; onPress: () => void }) {
  return (
    <Text style={styles.link} onPress={onPress} accessibilityRole="link">
      {label}
    </Text>
  );
}

export function FormScreen({ children, top = true }: { children: ReactNode; top?: boolean }) {
  const insets = useSafeAreaInsets();
  return (
    <KeyboardAwareScrollView
      style={styles.flex}
      contentContainerStyle={[styles.container, { paddingTop: (top ? insets.top : 0) + space.xl, paddingBottom: insets.bottom + space.xl }]}
      keyboardShouldPersistTaps="handled"
    >
      {children}
    </KeyboardAwareScrollView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  container: { paddingHorizontal: space.xl, gap: space.sm },
  label: { color: colors.muted, fontFamily: fonts.bodyMedium, fontSize: 13, marginTop: space.sm },
  input: {
    minHeight: 48,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.surface,
    color: colors.text,
    fontFamily: fonts.body,
    fontSize: 16,
    paddingHorizontal: space.md,
  },
  multi: { minHeight: 96, paddingTop: space.md, textAlignVertical: "top" },
  hint: { color: colors.muted, fontFamily: fonts.body, fontSize: 12 },
  error: { color: colors.danger, fontFamily: fonts.bodyMedium, fontSize: 14, marginVertical: space.sm },
  link: { color: colors.accent, fontFamily: fonts.bodyMedium, fontSize: 14, textAlign: "center", marginTop: space.lg },
});
