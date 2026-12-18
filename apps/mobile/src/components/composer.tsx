/**
 * Message input. Keeps its text in local state (typing re-renders only the
 * composer, never the list) and announces typing through `onTyping`.
 */
import { Ionicons } from "@expo/vector-icons";
import { memo, useState } from "react";
import { Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { t } from "@/i18n";
import { colors, fonts, radius, space } from "@/theme";

const MAX_LEN = 4000;

type Props = {
  placeholder: string;
  replyTo: { id: string; label: string } | null;
  onCancelReply: () => void;
  onSend: (text: string) => Promise<void>;
  onTyping: () => void;
  disabled?: boolean;
};

export const Composer = memo(function Composer({ placeholder, replyTo, onCancelReply, onSend, onTyping, disabled }: Props) {
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const canSend = text.trim().length > 0 && !busy && !disabled;

  const send = async () => {
    const body = text.trim();
    if (!body) return;
    setBusy(true);
    setText("");
    try {
      await onSend(body);
    } catch {
      setText((cur) => cur || body); // give the text back to retry
    } finally {
      setBusy(false);
    }
  };

  return (
    <View style={styles.wrap}>
      {replyTo ? (
        <View style={styles.replyBar}>
          <Text style={styles.replyText} numberOfLines={1}>
            ↪ {replyTo.label}
          </Text>
          <Pressable onPress={onCancelReply} hitSlop={8} accessibilityRole="button" accessibilityLabel={t("common.cancel")}>
            <Ionicons name="close" size={18} color={colors.muted} />
          </Pressable>
        </View>
      ) : null}
      <View style={styles.row}>
        <TextInput
          value={text}
          onChangeText={(v) => {
            setText(v);
            if (v) onTyping();
          }}
          placeholder={placeholder}
          placeholderTextColor={colors.muted}
          style={styles.input}
          multiline
          maxLength={MAX_LEN}
          editable={!disabled}
          accessibilityLabel={placeholder}
        />
        <Pressable
          onPress={send}
          disabled={!canSend}
          style={[styles.send, !canSend && { opacity: 0.4 }]}
          accessibilityRole="button"
          accessibilityLabel={t("chat.send")}
          hitSlop={6}
        >
          <Ionicons name="send" size={18} color={colors.bg} />
        </Pressable>
      </View>
    </View>
  );
});

const styles = StyleSheet.create({
  wrap: { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.border, backgroundColor: colors.bg },
  replyBar: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    paddingHorizontal: space.md,
    paddingTop: space.sm,
  },
  replyText: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, flex: 1, marginRight: space.sm },
  row: { flexDirection: "row", alignItems: "flex-end", padding: space.sm, gap: space.sm },
  input: {
    flex: 1,
    maxHeight: 140,
    minHeight: 44,
    borderRadius: radius.lg,
    backgroundColor: colors.surface,
    color: colors.text,
    fontFamily: fonts.body,
    fontSize: 15,
    paddingHorizontal: space.md,
    paddingTop: 11,
    paddingBottom: 11,
  },
  send: {
    width: 44,
    height: 44,
    borderRadius: 22,
    backgroundColor: colors.accent,
    alignItems: "center",
    justifyContent: "center",
  },
});
