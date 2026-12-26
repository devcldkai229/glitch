/**
 * Bottom action sheet. Android's Alert shows at most three buttons, so
 * message actions (react, reply, thread, edit, pin, copy, report, delete)
 * use this instead. One sheet per screen; open it with `useActionSheet`.
 */
import { Ionicons } from "@expo/vector-icons";
import { create } from "zustand";
import { Modal, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { colors, fonts, radius, space } from "@/theme";

export type SheetAction = {
  label: string;
  icon?: keyof typeof Ionicons.glyphMap;
  destructive?: boolean;
  onPress: () => void;
};
type SheetState = {
  open: boolean;
  title?: string;
  reactions?: { emoji: string; mine: boolean; onPress: () => void }[];
  actions: SheetAction[];
};

const useSheet = create<SheetState>(() => ({ open: false, actions: [] }));

export function showActionSheet(s: Omit<SheetState, "open">) {
  useSheet.setState({ ...s, open: true });
}
export function hideActionSheet() {
  useSheet.setState({ open: false });
}

/** Mount once near the root of the signed-in area. */
export function ActionSheetHost() {
  const s = useSheet();
  const insets = useSafeAreaInsets();
  const run = (fn: () => void) => {
    hideActionSheet();
    // Let the sheet close before a follow-up (another sheet, a prompt) opens.
    setTimeout(fn, 180);
  };
  return (
    <Modal visible={s.open} transparent animationType="slide" onRequestClose={hideActionSheet} statusBarTranslucent navigationBarTranslucent>
      <Pressable style={styles.backdrop} onPress={hideActionSheet} accessibilityLabel="close" />
      <View style={[styles.sheet, { paddingBottom: insets.bottom + space.sm }]}>
        <View style={styles.grabber} />
        {s.title ? (
          <Text style={styles.title} numberOfLines={2}>
            {s.title}
          </Text>
        ) : null}
        {s.reactions && s.reactions.length > 0 ? (
          <View style={styles.reactions}>
            {s.reactions.map((r) => (
              <Pressable
                key={r.emoji}
                onPress={() => run(r.onPress)}
                style={[styles.reaction, r.mine && styles.reactionMine]}
                accessibilityRole="button"
                accessibilityState={{ selected: r.mine }}
              >
                <Text style={styles.emoji}>{r.emoji}</Text>
              </Pressable>
            ))}
          </View>
        ) : null}
        <ScrollView style={styles.list} bounces={false}>
          {s.actions.map((a) => (
            <Pressable
              key={a.label}
              onPress={() => run(a.onPress)}
              style={({ pressed }) => [styles.action, pressed && styles.pressed]}
              accessibilityRole="button"
            >
              {a.icon ? <Ionicons name={a.icon} size={20} color={a.destructive ? colors.danger : colors.text} /> : null}
              <Text style={[styles.label, a.destructive && { color: colors.danger }]}>{a.label}</Text>
            </Pressable>
          ))}
        </ScrollView>
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: { flex: 1, backgroundColor: "rgba(0,0,0,0.5)" },
  sheet: {
    backgroundColor: colors.surface,
    borderTopLeftRadius: radius.lg,
    borderTopRightRadius: radius.lg,
    paddingTop: space.sm,
    maxHeight: "75%",
  },
  grabber: { alignSelf: "center", width: 36, height: 4, borderRadius: 2, backgroundColor: colors.border, marginBottom: space.sm },
  title: { color: colors.muted, fontFamily: fonts.body, fontSize: 13, paddingHorizontal: space.lg, paddingBottom: space.sm },
  reactions: { flexDirection: "row", justifyContent: "space-around", paddingHorizontal: space.lg, paddingBottom: space.sm },
  reaction: { width: 48, height: 48, borderRadius: 24, alignItems: "center", justifyContent: "center", backgroundColor: colors.surface2 },
  reactionMine: { borderWidth: 1, borderColor: colors.accent },
  emoji: { fontSize: 24 },
  list: { flexGrow: 0 },
  action: { flexDirection: "row", alignItems: "center", gap: space.md, paddingHorizontal: space.lg, minHeight: 50 },
  pressed: { backgroundColor: colors.surface2 },
  label: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 15 },
});
