/**
 * Text prompt. Android has no `Alert.prompt`, so renaming a channel or
 * typing a ban reason uses this small modal. One host per app; open it with
 * `showPrompt`.
 */
import { Modal, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { create } from "zustand";
import { t } from "@/i18n";
import { colors, fonts, radius, space } from "@/theme";

type PromptState = {
  open: boolean;
  title: string;
  message?: string;
  initial?: string;
  placeholder?: string;
  confirm?: string;
  destructive?: boolean;
  /** Empty input is allowed (for optional reasons). */
  allowEmpty?: boolean;
  maxLength?: number;
  onSubmit?: (text: string) => void;
  /** Current input. */
  text: string;
};

const usePrompt = create<PromptState>(() => ({ open: false, title: "", text: "" }));

export function showPrompt(p: Omit<PromptState, "open" | "text">) {
  usePrompt.setState({ message: undefined, initial: "", placeholder: undefined, confirm: undefined, destructive: false, allowEmpty: false, maxLength: 100, ...p, text: p.initial ?? "", open: true });
}

const close = () => usePrompt.setState({ open: false });
const setText = (text: string) => usePrompt.setState({ text });

export function PromptHost() {
  const s = usePrompt();
  const text = s.text;
  const ok = s.allowEmpty || text.trim().length > 0;
  const submit = () => {
    if (!ok) return;
    const fn = s.onSubmit;
    close();
    fn?.(text.trim());
  };
  return (
    <Modal visible={s.open} transparent animationType="fade" onRequestClose={close} statusBarTranslucent>
      <View style={styles.backdrop}>
        <View style={styles.card} accessibilityViewIsModal>
          <Text style={styles.title}>{s.title}</Text>
          {s.message ? <Text style={styles.message}>{s.message}</Text> : null}
          <TextInput
            value={text}
            onChangeText={setText}
            autoFocus
            placeholder={s.placeholder}
            placeholderTextColor={colors.muted}
            maxLength={s.maxLength}
            style={styles.input}
            onSubmitEditing={submit}
            returnKeyType="done"
            accessibilityLabel={s.title}
          />
          <View style={styles.row}>
            <Pressable onPress={close} style={styles.btn} accessibilityRole="button" hitSlop={6}>
              <Text style={styles.cancel}>{t("common.cancel")}</Text>
            </Pressable>
            <Pressable onPress={submit} disabled={!ok} style={[styles.btn, !ok && { opacity: 0.4 }]} accessibilityRole="button" hitSlop={6}>
              <Text style={[styles.confirm, s.destructive && { color: colors.danger }]}>{s.confirm ?? t("admin.save")}</Text>
            </Pressable>
          </View>
        </View>
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: { flex: 1, backgroundColor: "rgba(0,0,0,0.55)", justifyContent: "center", padding: space.xl },
  card: { backgroundColor: colors.surface, borderRadius: radius.lg, padding: space.lg, gap: space.sm },
  title: { color: colors.text, fontFamily: fonts.bodyBold, fontSize: 17 },
  message: { color: colors.muted, fontFamily: fonts.body, fontSize: 14 },
  input: {
    minHeight: 46,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.bg,
    color: colors.text,
    fontFamily: fonts.body,
    fontSize: 16,
    paddingHorizontal: space.md,
    marginTop: space.xs,
  },
  row: { flexDirection: "row", justifyContent: "flex-end", gap: space.lg, marginTop: space.sm },
  btn: { paddingVertical: space.sm, paddingHorizontal: space.xs },
  cancel: { color: colors.muted, fontFamily: fonts.bodyMedium, fontSize: 15 },
  confirm: { color: colors.accent, fontFamily: fonts.bodyBold, fontSize: 15 },
});
