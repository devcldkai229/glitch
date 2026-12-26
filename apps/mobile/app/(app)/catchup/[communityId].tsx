/**
 * Catch-up (AI-5) for one community, streamed from
 * GET /api/bff/catchup-events: unread scope first, channel points as they are
 * summarised, then the digest. Every point opens its channel.
 */
import { useQuery } from "@tanstack/react-query";
import { Stack, useLocalSearchParams, useRouter } from "expo-router";
import { useCallback, useEffect, useState } from "react";
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { Body, Button, Muted } from "@/components/ui";
import { t } from "@/i18n";
import { api, ApiError } from "@/lib/api";
import { getWorkspace } from "@/lib/bff";
import { qk } from "@/lib/query";
import { streamSse } from "@/lib/stream";
import { colors, fonts, radius, space } from "@/theme";

type Entry = { text: string; message_ids: string[]; channel_id?: string };
type Digest = {
  digest_id: string | null;
  quiet: boolean;
  unread_total: number;
  generated_by?: "model" | "fallback";
  highlights: { title: string; why?: string; channel_id?: string }[];
  for_you: Entry[];
  channels: { channel_id: string; bullets: Entry[] }[];
};

export default function Catchup() {
  const { communityId } = useLocalSearchParams<{ communityId: string }>();
  const router = useRouter();
  const ws = useQuery({ queryKey: qk.workspace(communityId), queryFn: () => getWorkspace(communityId) });
  const channelName = useCallback(
    (id?: string) => ws.data?.channels.find((c) => c.id === id)?.name ?? "",
    [ws.data],
  );
  const [unread, setUnread] = useState<number | null>(null);
  const [live, setLive] = useState<Record<string, Entry[]>>({});
  const [digest, setDigest] = useState<Digest | null>(null);
  const [state, setState] = useState<"loading" | "done" | "failed" | "denied">("loading");
  const [rated, setRated] = useState<1 | -1 | null>(null);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const ctl = new AbortController();
    let gotDigest = false;
    streamSse(
      "GET",
      `/api/bff/catchup-events?community=${encodeURIComponent(communityId)}`,
      undefined,
      (ev, data) => {
        const d = data as Record<string, unknown>;
        if (ev.event === "scope") setUnread(typeof d.unread_total === "number" ? d.unread_total : null);
        else if (ev.event === "channel" && typeof d.channel_id === "string") {
          const id = d.channel_id;
          setLive((cur) => ({ ...cur, [id]: (d.bullets as Entry[]) ?? [] }));
        } else if (ev.event === "digest") {
          gotDigest = true;
          setDigest(d as unknown as Digest);
          setState("done");
        } else if (ev.event === "error") setState(d.code === "AI_DISABLED" || d.code === "forbidden" ? "denied" : "failed");
      },
      ctl.signal,
    )
      .then(() => {
        if (!gotDigest && !ctl.signal.aborted) setState((s) => (s === "loading" ? "failed" : s));
      })
      .catch((err) => {
        if (!ctl.signal.aborted) setState(err instanceof ApiError && err.status === 403 ? "denied" : "failed");
      });
    return () => ctl.abort();
  }, [communityId, attempt]);

  const retry = () => {
    setState("loading");
    setDigest(null);
    setLive({});
    setRated(null);
    setAttempt((a) => a + 1);
  };
  const open = (channelId?: string) => {
    if (channelId) router.push({ pathname: "/chat/[id]", params: { id: channelId, kind: "channel", title: channelName(channelId) } });
  };
  const rate = (r: 1 | -1) => {
    if (!digest?.digest_id || rated) return;
    setRated(r);
    void api("POST", `/api/gw/catchup/v1/digests/${encodeURIComponent(digest.digest_id)}/feedback`, { body: { rating: r } }).catch(
      () => undefined,
    );
  };

  const channels = digest ? digest.channels : Object.entries(live).map(([channel_id, bullets]) => ({ channel_id, bullets }));

  return (
    <ScrollView style={styles.flex} contentContainerStyle={styles.content}>
      <Stack.Screen options={{ title: t("catchup.title") }} />
      {unread !== null ? <Muted>{t("catchup.unread", { count: unread })}</Muted> : null}
      {state === "loading" && channels.length === 0 ? (
        <View style={styles.row}>
          <ActivityIndicator color={colors.accent} />
          <Muted>{t("catchup.loading")}</Muted>
        </View>
      ) : null}
      {state === "failed" ? (
        <View style={{ gap: space.md }}>
          <Body>{t("catchup.failed")}</Body>
          <Button label={t("common.retry")} onPress={retry} />
        </View>
      ) : null}
      {state === "denied" ? <Body>{t("catchup.denied")}</Body> : null}
      {digest?.quiet ? <Body>{t("catchup.quiet")}</Body> : null}
      {digest?.generated_by === "fallback" ? <Muted>{t("catchup.fallback")}</Muted> : null}

      {digest && digest.highlights.length > 0 ? (
        <View style={styles.section}>
          <Text style={styles.heading}>{t("catchup.highlights")}</Text>
          {digest.highlights.map((h, i) => (
            <Pressable key={i} onPress={() => open(h.channel_id)} style={styles.card} accessibilityRole="link">
              <Text style={styles.cardTitle}>{h.title}</Text>
              {h.why ? <Muted>{h.why}</Muted> : null}
              {h.channel_id ? <Text style={styles.channel}># {channelName(h.channel_id)}</Text> : null}
            </Pressable>
          ))}
        </View>
      ) : null}

      {digest && digest.for_you.length > 0 ? (
        <View style={styles.section}>
          <Text style={styles.heading}>{t("catchup.forYou")}</Text>
          {digest.for_you.map((e, i) => (
            <Pressable key={i} onPress={() => open(e.channel_id)} style={styles.bullet} accessibilityRole="link">
              <Body>• {e.text}</Body>
            </Pressable>
          ))}
        </View>
      ) : null}

      {channels.length > 0 ? (
        <View style={styles.section}>
          <Text style={styles.heading}>{t("catchup.channels")}</Text>
          {channels.map((c) => (
            <Pressable key={c.channel_id} onPress={() => open(c.channel_id)} style={styles.card} accessibilityRole="link">
              <Text style={styles.channel}># {channelName(c.channel_id)}</Text>
              {c.bullets.map((b, i) => (
                <Body key={i}>• {b.text}</Body>
              ))}
            </Pressable>
          ))}
        </View>
      ) : null}

      {state === "done" && digest?.digest_id ? (
        <View style={styles.row}>
          <Pressable onPress={() => rate(1)} style={[styles.chip, rated === 1 && styles.chipOn]} accessibilityRole="button">
            <Text style={styles.chipText}>👍 {t("ask.helpful")}</Text>
          </Pressable>
          <Pressable onPress={() => rate(-1)} style={[styles.chip, rated === -1 && styles.chipOn]} accessibilityRole="button">
            <Text style={styles.chipText}>👎 {t("ask.notHelpful")}</Text>
          </Pressable>
        </View>
      ) : null}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  content: { padding: space.lg, gap: space.md, paddingBottom: space.xl * 2 },
  row: { flexDirection: "row", alignItems: "center", gap: space.sm, flexWrap: "wrap" },
  section: { gap: space.sm },
  heading: { color: colors.muted, fontFamily: fonts.bodyBold, fontSize: 12, letterSpacing: 1, marginTop: space.md },
  card: { backgroundColor: colors.surface, borderRadius: radius.md, padding: space.md, gap: 4 },
  cardTitle: { color: colors.text, fontFamily: fonts.bodyBold, fontSize: 15 },
  channel: { color: colors.accent, fontFamily: fonts.bodyMedium, fontSize: 13 },
  bullet: { paddingVertical: 4 },
  chip: { borderWidth: 1, borderColor: colors.border, borderRadius: radius.pill, paddingHorizontal: space.md, paddingVertical: 6 },
  chipOn: { borderColor: colors.accent, backgroundColor: colors.surface2 },
  chipText: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 13 },
});
