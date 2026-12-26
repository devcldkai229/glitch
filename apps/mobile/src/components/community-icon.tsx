/**
 * Community icon: the uploaded icon through the BFF asset route (session
 * header, disk cache keyed by version), else the first letter on a rounded
 * square. Never a person's avatar style, so communities and people differ.
 */
import { Image } from "expo-image";
import { memo } from "react";
import { StyleSheet, Text, View } from "react-native";
import { BFF_URL, sessionHeaders } from "@/lib/api";
import { colors, fonts } from "@/theme";

const PALETTE = ["#7eb6ff", "#f5b14c", "#4ade80", "#f87171", "#c084fc", "#38bdf8", "#fb923c", "#a3e635"];

function hash(s: string): number {
  let h = 0;
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) | 0;
  return Math.abs(h);
}

export const CommunityIcon = memo(function CommunityIcon({
  id,
  name,
  version,
  size = 44,
}: {
  id: string;
  name: string;
  /** Icon version (discovery `icon_v`, or the object key's file name); null = no icon. */
  version?: string | null;
  size?: number;
}) {
  const box = { width: size, height: size, borderRadius: size * 0.28 };
  if (version) {
    const uri = `${BFF_URL}/api/community-assets/${id}/icon?v=${encodeURIComponent(version)}`;
    return (
      <Image
        source={{ uri, headers: sessionHeaders(), cacheKey: `${id}:${version}` }}
        style={[box, styles.bg]}
        cachePolicy="memory-disk"
        recyclingKey={id}
        transition={120}
      />
    );
  }
  return (
    <View style={[styles.fallback, box, { backgroundColor: PALETTE[hash(id) % PALETTE.length] }]}>
      <Text style={[styles.letter, { fontSize: size * 0.42 }]}>{(name.trim()[0] ?? "?").toUpperCase()}</Text>
    </View>
  );
});

/**
 * Cache version for an icon object key from the shell. The asset route takes
 * hex only; the value just busts caches when the key changes (FNV-1a).
 */
export function iconVersion(objectKey: string | null | undefined): string | null {
  if (!objectKey) return null;
  let h = 0x811c9dc5;
  for (let i = 0; i < objectKey.length; i++) {
    h ^= objectKey.charCodeAt(i);
    h = Math.imul(h, 0x01000193) >>> 0;
  }
  return h.toString(16).padStart(8, "0");
}

const styles = StyleSheet.create({
  bg: { backgroundColor: colors.surface2 },
  fallback: { alignItems: "center", justifyContent: "center" },
  letter: { color: colors.bg, fontFamily: fonts.bodyBold },
});
