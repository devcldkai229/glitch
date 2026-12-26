/**
 * Message input. Keeps its text in local state (typing re-renders only the
 * composer, never the list) and announces typing through `onTyping`.
 * Also picks attachments (photo picker / file picker, no storage
 * permission) and edits a message when `editing` is set (the parent gives
 * the composer a new `key` per edit, so the text starts from the message).
 */
import { Ionicons } from "@expo/vector-icons";
import * as DocumentPicker from "expo-document-picker";
import * as ImagePicker from "expo-image-picker";
import { memo, useState } from "react";
import { ActivityIndicator, Alert, Pressable, ScrollView, StyleSheet, Text, TextInput, View } from "react-native";
import { t } from "@/i18n";
import { prepare, UploadError, type PickedFile, type ReadyFile } from "@/lib/upload";
import { formatBytes, MAX_FILES_PER_MESSAGE } from "@/lib/upload-policy";
import { colors, fonts, radius, space } from "@/theme";
import { showActionSheet } from "./action-sheet";

const MAX_LEN = 4000;

type Props = {
  placeholder: string;
  replyTo: { id: string; label: string } | null;
  onCancelReply: () => void;
  onSend: (text: string, files: ReadyFile[]) => Promise<void>;
  onTyping: () => void;
  disabled?: boolean;
  /** Attachments allowed here (not in threads or while editing). */
  allowFiles?: boolean;
  editing?: { id: string; body: string } | null;
  onCancelEdit?: () => void;
  /** Opens the sticker picker (hidden while editing). */
  onSticker?: () => void;
};

export const Composer = memo(function Composer({
  placeholder,
  replyTo,
  onCancelReply,
  onSend,
  onTyping,
  disabled,
  allowFiles = true,
  editing,
  onCancelEdit,
  onSticker,
}: Props) {
  const [text, setText] = useState(editing?.body ?? "");
  const [files, setFiles] = useState<ReadyFile[]>([]);
  const [busy, setBusy] = useState(false);
  const canSend = (text.trim().length > 0 || (files.length > 0 && !editing)) && !busy && !disabled;

  const add = async (picked: PickedFile[]) => {
    const room = MAX_FILES_PER_MESSAGE - files.length;
    if (picked.length > room) Alert.alert(t("attach.tooMany", { max: MAX_FILES_PER_MESSAGE }));
    const ready: ReadyFile[] = [];
    let rejected = 0;
    for (const p of picked.slice(0, Math.max(0, room))) {
      try {
        ready.push(await prepare(p));
      } catch (err) {
        if (err instanceof UploadError) rejected++;
      }
    }
    if (rejected) Alert.alert(t("attach.unsupported"));
    if (ready.length) setFiles((cur) => [...cur, ...ready].slice(0, MAX_FILES_PER_MESSAGE));
  };

  const pickImages = async () => {
    const r = await ImagePicker.launchImageLibraryAsync({
      mediaTypes: ["images", "videos"],
      allowsMultipleSelection: true,
      selectionLimit: MAX_FILES_PER_MESSAGE - files.length,
      quality: 0.85,
    });
    if (!r.canceled) await add(r.assets.map((a) => ({ uri: a.uri, name: a.fileName, mimeType: a.mimeType, size: a.fileSize })));
  };
  const pickFiles = async () => {
    const r = await DocumentPicker.getDocumentAsync({ multiple: true, copyToCacheDirectory: true });
    if (!r.canceled) await add(r.assets.map((a) => ({ uri: a.uri, name: a.name, mimeType: a.mimeType, size: a.size })));
  };
  const attach = () =>
    showActionSheet({
      actions: [
        { label: t("attach.photos"), icon: "images-outline", onPress: () => void pickImages() },
        { label: t("attach.files"), icon: "document-attach-outline", onPress: () => void pickFiles() },
      ],
    });

  const send = async () => {
    const body = text.trim();
    if (!canSend) return;
    const sending = files;
    setBusy(true);
    setText("");
    setFiles([]);
    try {
      await onSend(body, sending);
    } catch {
      // Give the text and files back to retry.
      setText((cur) => cur || body);
      setFiles((cur) => (cur.length ? cur : sending));
    } finally {
      setBusy(false);
    }
  };

  return (
    <View style={styles.wrap}>
      {editing ? (
        <View style={styles.replyBar}>
          <Text style={[styles.replyText, { color: colors.accent }]} numberOfLines={1}>
            ✎ {t("chat.editing")}
          </Text>
          <Pressable onPress={onCancelEdit} hitSlop={8} accessibilityRole="button" accessibilityLabel={t("common.cancel")}>
            <Ionicons name="close" size={18} color={colors.muted} />
          </Pressable>
        </View>
      ) : replyTo ? (
        <View style={styles.replyBar}>
          <Text style={styles.replyText} numberOfLines={1}>
            ↪ {replyTo.label}
          </Text>
          <Pressable onPress={onCancelReply} hitSlop={8} accessibilityRole="button" accessibilityLabel={t("common.cancel")}>
            <Ionicons name="close" size={18} color={colors.muted} />
          </Pressable>
        </View>
      ) : null}
      {files.length > 0 ? (
        <ScrollView horizontal style={styles.chips} contentContainerStyle={styles.chipsRow} showsHorizontalScrollIndicator={false}>
          {files.map((f, i) => (
            <View key={`${f.uri}:${i}`} style={styles.chip}>
              <Ionicons name={f.type.startsWith("image/") ? "image-outline" : "document-outline"} size={16} color={colors.muted} />
              <Text style={styles.chipText} numberOfLines={1}>
                {f.name} · {formatBytes(f.size)}
              </Text>
              {!busy ? (
                <Pressable
                  onPress={() => setFiles((cur) => cur.filter((_, j) => j !== i))}
                  hitSlop={8}
                  accessibilityRole="button"
                  accessibilityLabel={t("attach.remove")}
                >
                  <Ionicons name="close-circle" size={16} color={colors.muted} />
                </Pressable>
              ) : null}
            </View>
          ))}
        </ScrollView>
      ) : null}
      <View style={styles.row}>
        {allowFiles && !editing ? (
          <Pressable
            onPress={attach}
            disabled={busy || disabled || files.length >= MAX_FILES_PER_MESSAGE}
            style={styles.plus}
            accessibilityRole="button"
            accessibilityLabel={t("attach.add")}
            hitSlop={6}
          >
            <Ionicons name="add-circle-outline" size={28} color={colors.muted} />
          </Pressable>
        ) : null}
        <TextInput
          value={text}
          onChangeText={(v) => {
            setText(v);
            if (v && !editing) onTyping();
          }}
          placeholder={placeholder}
          placeholderTextColor={colors.muted}
          style={styles.input}
          multiline
          maxLength={MAX_LEN}
          editable={!disabled}
          autoFocus={!!editing}
          accessibilityLabel={placeholder}
        />
        {onSticker && !editing && !text ? (
          <Pressable onPress={onSticker} disabled={busy || disabled} style={styles.plus} accessibilityRole="button" accessibilityLabel={t("stickers.open")} hitSlop={6}>
            <Ionicons name="happy-outline" size={26} color={colors.muted} />
          </Pressable>
        ) : null}
        <Pressable
          onPress={() => void send()}
          disabled={!canSend}
          style={[styles.send, !canSend && { opacity: 0.4 }]}
          accessibilityRole="button"
          accessibilityLabel={editing ? t("chat.save") : t("chat.send")}
          hitSlop={6}
        >
          {busy ? <ActivityIndicator color={colors.bg} /> : <Ionicons name={editing ? "checkmark" : "send"} size={18} color={colors.bg} />}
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
  chips: { flexGrow: 0, paddingTop: space.sm },
  chipsRow: { gap: space.sm, paddingHorizontal: space.md },
  chip: {
    flexDirection: "row",
    alignItems: "center",
    gap: 6,
    backgroundColor: colors.surface,
    borderRadius: radius.pill,
    paddingHorizontal: space.md,
    paddingVertical: 6,
    maxWidth: 240,
  },
  chipText: { color: colors.text, fontFamily: fonts.body, fontSize: 12, flexShrink: 1 },
  row: { flexDirection: "row", alignItems: "flex-end", padding: space.sm, gap: space.sm },
  plus: { height: 44, justifyContent: "center" },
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
