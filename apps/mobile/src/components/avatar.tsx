/**
 * Avatar: the uploaded image through the BFF (with the session header,
 * cached by expo-image), the DiceBear drawing for a seed (lib/dicebear.ts,
 * same art as the web), or initials when there is neither.
 */
import { Image } from "expo-image";
import { memo } from "react";
import { StyleSheet, Text, View } from "react-native";
import { SvgXml } from "react-native-svg";
import { BFF_URL, sessionHeaders } from "@/lib/api";
import { dicebearSvg } from "@/lib/dicebear";
import { colors, fonts } from "@/theme";

const PALETTE = ["#7eb6ff", "#f5b14c", "#4ade80", "#f87171", "#c084fc", "#38bdf8", "#fb923c", "#a3e635"];

function hash(s: string): number {
  let h = 0;
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) | 0;
  return Math.abs(h);
}

export const Avatar = memo(function Avatar({
  name,
  seed,
  size = 36,
}: {
  name: string;
  /** avatarSeed from the profile: a DiceBear seed or "/api/avatar/…" for an upload. */
  seed?: string | null;
  size?: number;
}) {
  const uploaded = seed?.startsWith("/api/avatar/") ? `${BFF_URL}${seed}` : null;
  const style = { width: size, height: size, borderRadius: size / 2 };
  if (uploaded) {
    return (
      <Image
        source={{ uri: uploaded, headers: sessionHeaders(), cacheKey: seed ?? undefined }}
        style={style}
        cachePolicy="memory-disk"
        recyclingKey={seed ?? undefined}
        transition={120}
        accessibilityIgnoresInvertColors
      />
    );
  }
  if (seed) {
    return (
      <View style={[styles.clip, style]}>
        <SvgXml xml={dicebearSvg(seed)} width={size} height={size} />
      </View>
    );
  }
  const letter = (name.trim()[0] ?? "?").toUpperCase();
  return (
    <View style={[styles.fallback, style, { backgroundColor: PALETTE[hash(seed || name) % PALETTE.length] }]}>
      <Text style={[styles.letter, { fontSize: size * 0.42 }]}>{letter}</Text>
    </View>
  );
});

const styles = StyleSheet.create({
  fallback: { alignItems: "center", justifyContent: "center" },
  clip: { overflow: "hidden", backgroundColor: colors.surface2 },
  letter: { color: colors.bg, fontFamily: fonts.bodyBold },
});
