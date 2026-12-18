/**
 * Watch a live broadcast (view only). The HLS playlist and every segment
 * carry the short-lived playback grant as the Basic password (Broadcast
 * reads `grant` from the query, else the password); the grant is renewed a
 * minute before it expires. Going live from the phone is out of scope.
 */
import { useEvent } from "expo";
import { Stack, useLocalSearchParams } from "expo-router";
import { useVideoPlayer, VideoView, type VideoSource } from "expo-video";
import { useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { Body, Button, Loading, Muted } from "@/components/ui";
import { t } from "@/i18n";
import { api, ApiError, BFF_URL } from "@/lib/api";
import { colors, space } from "@/theme";

type Playback = { url: string; grant: string; expires_at: string };

function sourceOf(pb: Playback): VideoSource {
  const uri = new URL(pb.url, BFF_URL).toString();
  return { uri, headers: { Authorization: `Basic ${btoa(`viewer:${pb.grant}`)}` }, contentType: "hls" };
}

export default function Live() {
  const { broadcastId, title } = useLocalSearchParams<{ broadcastId: string; title?: string }>();
  const player = useVideoPlayer(null, (p) => {
    p.staysActiveInBackground = false;
  });
  const { status } = useEvent(player, "statusChange", { status: player.status });
  const [state, setState] = useState<"loading" | "playing" | "ended" | "failed">("loading");
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout> | null = null;
    const grant = async (first: boolean) => {
      try {
        const pb = await api<Playback>("POST", `/api/gw/broadcast/v1/broadcasts/${encodeURIComponent(broadcastId)}/playback`);
        if (cancelled) return;
        await player.replaceAsync(sourceOf(pb));
        if (first) player.play();
        setState("playing");
        const ms = Math.max(15_000, new Date(pb.expires_at).getTime() - Date.now() - 60_000);
        timer = setTimeout(() => void grant(false), ms);
      } catch (err) {
        if (cancelled) return;
        setState(err instanceof ApiError && (err.status === 404 || err.status === 409 || err.status === 410) ? "ended" : "failed");
      }
    };
    void grant(true);
    return () => {
      cancelled = true;
      if (timer) clearTimeout(timer);
      player.pause();
    };
  }, [broadcastId, attempt, player]);

  const failed = state === "failed" || (state === "playing" && status === "error");

  return (
    <View style={styles.flex}>
      <Stack.Screen options={{ title: title ?? t("live.title") }} />
      <View style={styles.video}>
        {state === "playing" && !failed ? (
          <VideoView player={player} style={StyleSheet.absoluteFill} contentFit="contain" nativeControls />
        ) : null}
        {state === "loading" || (state === "playing" && status === "loading") ? <Loading /> : null}
      </View>
      <View style={styles.info}>
        {state === "loading" ? <Muted>{t("live.loading")}</Muted> : null}
        {state === "ended" ? <Body>{t("live.ended")}</Body> : null}
        {failed ? (
          <>
            <Body>{t("live.failed")}</Body>
            <Button label={t("common.retry")} onPress={() => {
                setState("loading");
                setAttempt((a) => a + 1);
              }} />
          </>
        ) : null}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  video: { width: "100%", aspectRatio: 16 / 9, backgroundColor: "#000", justifyContent: "center" },
  info: { padding: space.lg, gap: space.md },
});
