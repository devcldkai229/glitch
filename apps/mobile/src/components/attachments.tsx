/**
 * Message attachments. Images show inline (short-lived signed URL, cached
 * by expo-image on disk, sized from the stored dimensions so rows do not
 * jump); other files are a row that opens the file. Files that are still
 * being scanned, or were blocked, are never fetched.
 */
import { Ionicons } from "@expo/vector-icons";
import { Image } from "expo-image";
import { memo, useState } from "react";
import { ActivityIndicator, Linking, Modal, Pressable, StyleSheet, Text, View } from "react-native";
import type { AttachmentWire } from "@glitch/client/messaging/wire";
import { t } from "@/i18n";
import { messaging } from "@/lib/bff";
import { useAttachmentUrl } from "@/lib/upload";
import { formatBytes } from "@/lib/upload-policy";
import { colors, fonts, radius, space } from "@/theme";

const MAX_W = 260;
const MAX_H = 300;

function fit(w: number | null, h: number | null): { width: number; height: number } {
  if (!w || !h) return { width: MAX_W, height: 180 };
  const scale = Math.min(MAX_W / w, MAX_H / h, 1);
  return { width: Math.max(80, Math.round(w * scale)), height: Math.max(60, Math.round(h * scale)) };
}

const InlineImage = memo(function InlineImage({ a }: { a: AttachmentWire }) {
  const url = useAttachmentUrl(a.id);
  const [open, setOpen] = useState(false);
  const size = fit(a.width, a.height);
  return (
    <>
      <Pressable onPress={() => url.data && setOpen(true)} accessibilityRole="imagebutton" accessibilityLabel={a.filename}>
        <View style={[styles.imageBox, size]}>
          {url.data ? (
            <Image source={{ uri: url.data.url }} style={size} contentFit="cover" recyclingKey={a.id} cachePolicy="disk" transition={120} />
          ) : url.isError ? (
            <Ionicons name="image-outline" size={28} color={colors.muted} />
          ) : (
            <ActivityIndicator color={colors.muted} />
          )}
        </View>
      </Pressable>
      {open && url.data ? (
        <Modal visible transparent animationType="fade" onRequestClose={() => setOpen(false)} statusBarTranslucent>
          <Pressable style={styles.viewer} onPress={() => setOpen(false)} accessibilityLabel={t("common.close")}>
            <Image source={{ uri: url.data.url }} style={StyleSheet.absoluteFill} contentFit="contain" recyclingKey={`${a.id}:full`} />
          </Pressable>
        </Modal>
      ) : null}
    </>
  );
});

function FileRow({ a }: { a: AttachmentWire }) {
  const [busy, setBusy] = useState(false);
  const open = async () => {
    setBusy(true);
    try {
      const { url } = await messaging.attachmentUrl(a.id);
      await Linking.openURL(url);
    } catch {
      /* the row stays; tapping again retries */
    } finally {
      setBusy(false);
    }
  };
  const icon: keyof typeof Ionicons.glyphMap =
    a.content_type === "application/pdf" ? "document-text-outline" : a.content_type.startsWith("video/") ? "film-outline" : "document-outline";
  return (
    <Pressable onPress={() => void open()} style={styles.file} accessibilityRole="button" accessibilityLabel={a.filename}>
      <Ionicons name={icon} size={22} color={colors.accent} />
      <View style={styles.fileText}>
        <Text style={styles.fileName} numberOfLines={1}>
          {a.filename}
        </Text>
        <Text style={styles.fileSize}>{formatBytes(a.size)}</Text>
      </View>
      {busy ? <ActivityIndicator color={colors.muted} /> : <Ionicons name="open-outline" size={18} color={colors.muted} />}
    </Pressable>
  );
}

export const Attachments = memo(function Attachments({ items }: { items: AttachmentWire[] }) {
  return (
    <View style={styles.wrap}>
      {[...items]
        .sort((x, y) => x.position - y.position)
        .map((a) => {
          if (a.scan_state && a.scan_state !== "CLEAN") {
            const blocked = a.scan_state === "QUARANTINED" || a.scan_state === "FAILED";
            return (
              <View key={a.id} style={styles.file}>
                <Ionicons name={blocked ? "warning-outline" : "time-outline"} size={20} color={blocked ? colors.warning : colors.muted} />
                <Text style={styles.fileSize} numberOfLines={1}>
                  {blocked ? t("attach.blocked") : t("attach.scanning")} · {a.filename}
                </Text>
              </View>
            );
          }
          return a.content_type.startsWith("image/") ? <InlineImage key={a.id} a={a} /> : <FileRow key={a.id} a={a} />;
        })}
    </View>
  );
});

const styles = StyleSheet.create({
  wrap: { gap: space.xs, marginTop: space.xs },
  imageBox: { borderRadius: radius.md, overflow: "hidden", backgroundColor: colors.surface, alignItems: "center", justifyContent: "center" },
  viewer: { flex: 1, backgroundColor: "#000" },
  file: {
    flexDirection: "row",
    alignItems: "center",
    gap: space.sm,
    backgroundColor: colors.surface,
    borderRadius: radius.md,
    padding: space.sm,
    maxWidth: 300,
  },
  fileText: { flex: 1, minWidth: 0 },
  fileName: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 14 },
  fileSize: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, flexShrink: 1 },
});
