/**
 * Watch a live broadcast: the HLS player, gift effects and reactions over it,
 * the live chat below, and the gift sheet (Coins only). The HLS playlist and
 * every segment carry the short-lived playback grant as the Basic password;
 * the grant is renewed a minute before it expires. Chat, reactions and gift
 * frames come from the live lane (lib/live.ts).
 */
import { Ionicons } from "@expo/vector-icons";
import type { ChatLine } from "@glitch/client/live/chat";
import { useEvent } from "expo";
import { Stack, useLocalSearchParams } from "expo-router";
import { useVideoPlayer, VideoView, type VideoSource } from "expo-video";
import { memo, useCallback, useEffect, useMemo, useState } from "react";
import { FlatList, KeyboardAvoidingView, Pressable, StyleSheet, Text, TextInput, useWindowDimensions, View } from "react-native";
import { GiftOverlay, pickName } from "@/components/live/gift-overlay";
import { GiftSheet } from "@/components/live/gift-sheet";
import { GoalBar } from "@/components/live/goal-bar";
import { openLineActions } from "@/components/live/line-actions";
import { Body, Button, Loading, Muted } from "@/components/ui";
import { t } from "@/i18n";
import { api, ApiError, BFF_URL } from "@/lib/api";
import { modKeys, useLiveBoard } from "@/lib/live-mod";
import { queryClient } from "@/lib/query";
import { useAuth } from "@/lib/session";
import { LIVE_REACTIONS, useBroadcast, useGifts, useLiveLane, useLiveNames, type ProfileRef } from "@/lib/live";
import { colors, fonts, radius, space } from "@/theme";

type Playback = { url: string; grant: string; expires_at: string };

function sourceOf(pb: Playback): VideoSource {
  const uri = new URL(pb.url, BFF_URL).toString();
  return { uri, headers: { Authorization: `Basic ${btoa(`viewer:${pb.grant}`)}` }, contentType: "hls" };
}

const NOTICE: Record<string, string> = {
  rate_limited: "live.rateLimited",
  chat_not_allowed: "live.notAllowed",
};

const Line = memo(function Line({ line, who, giftName, onLong }: { line: ChatLine; who?: ProfileRef; giftName?: string; onLong?: (line: ChatLine, name: string) => void }) {
  const name = who?.displayName ?? t("fx.someone");
  if (line.gift) {
    return (
      <Text style={[styles.line, styles.giftLine]}>
        🎁 {t("live.sentBy", { name, qty: line.gift.quantity, gift: giftName ?? line.gift.sku })}
      </Text>
    );
  }
  return (
    <Text style={styles.line} onLongPress={onLong ? () => onLong(line, name) : undefined} suppressHighlighting>
      <Text style={[styles.author, line.role === "HOST" && styles.host]}>{name}</Text> {line.text}
    </Text>
  );
});

export default function Live() {
  const { broadcastId, title } = useLocalSearchParams<{ broadcastId: string; title?: string }>();
  const { width, height } = useWindowDimensions();
  const detail = useBroadcast(broadcastId);
  const b = detail.data?.broadcast;
  const lane = useLiveLane(broadcastId);
  const authorIds = useMemo(() => [...lane.lines.map((l) => l.user_id), ...lane.gifts.map((g) => g.sender_id)], [lane.lines, lane.gifts]);
  const names = useLiveNames(authorIds);
  const catalog = useGifts(lane.lines.some((l) => l.gift) || Boolean(b?.gifts_enabled));
  const giftNames = useMemo(() => Object.fromEntries((catalog.data?.items ?? []).map((g) => [g.sku, pickName(g.name)])), [catalog.data]);
  const [text, setText] = useState("");
  const me = useAuth((s) => s.user?.id);
  const board = useLiveBoard(broadcastId, Boolean(b?.gifts_enabled));
  const giftCount = lane.gifts.length;
  useEffect(() => {
    if (giftCount) void queryClient.invalidateQueries({ queryKey: modKeys.board(broadcastId) });
  }, [giftCount, broadcastId]);
  const canModerate = lane.role === "HOST" || lane.role === "COHOST" || lane.role === "MODERATOR";
  const onLong = useCallback(
    (line: ChatLine, name: string) => openLineActions({ broadcastId, line, name, role: lane.role, remove: lane.remove, me }),
    [broadcastId, lane.role, lane.remove, me],
  );
  const [sheet, setSheet] = useState(false);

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

  const ended = state === "ended" || lane.ended;
  const failed = !ended && (state === "failed" || (state === "playing" && status === "error"));
  // Portrait lives take a good part of the screen height; landscape lives are 16:9.
  const box = b?.orientation === "PORTRAIT" ? { width, height: Math.min((width * 16) / 9, height * 0.55) } : { width, height: (width * 9) / 16 };
  const lines = useMemo(() => [...lane.lines].reverse(), [lane.lines]);

  const send = () => {
    const msg = text.trim();
    if (msg && lane.sendChat(msg)) setText("");
  };

  return (
    <KeyboardAvoidingView style={styles.flex}>
      <Stack.Screen options={{ title: b?.title ?? title ?? t("live.title") }} />
      <View style={[styles.video, box]}>
        {state === "playing" && !failed && !ended ? (
          <VideoView player={player} style={StyleSheet.absoluteFill} contentFit="contain" nativeControls={false} />
        ) : null}
        {state === "loading" || (state === "playing" && status === "loading") ? <Loading /> : null}
        {board.data?.goal ? (
          <View style={styles.goal} pointerEvents="none">
            <GoalBar goal={board.data.goal} giftName={(sku) => giftNames[sku] ?? sku} />
          </View>
        ) : null}
        <GiftOverlay gifts={lane.gifts} bursts={lane.bursts} names={names.data} box={box} onGiftDone={lane.dropGift} />
        {lane.viewers > 0 ? (
          <View style={styles.viewers}>
            <Ionicons name="eye" size={12} color="#fff" />
            <Text style={styles.viewersText}>{t(lane.viewers === 1 ? "live.viewers_one" : "live.viewers_other", { count: lane.viewers })}</Text>
          </View>
        ) : null}
      </View>

      {ended || failed || lane.removed ? (
        <View style={styles.info}>
          {lane.removed ? <Body>{t("live.removed")}</Body> : ended ? <Body>{t("live.ended")}</Body> : null}
          {failed && !lane.removed ? (
            <>
              <Body>{t("live.failed")}</Body>
              <Button
                label={t("common.retry")}
                onPress={() => {
                  setState("loading");
                  setAttempt((a) => a + 1);
                }}
              />
            </>
          ) : null}
        </View>
      ) : null}

      <FlatList
        style={styles.chat}
        contentContainerStyle={styles.chatContent}
        data={lines}
        inverted
        keyExtractor={(l) => l.id}
        renderItem={({ item }) => (
          <Line line={item} who={names.data?.[item.user_id]} giftName={item.gift ? giftNames[item.gift.sku] : undefined} onLong={canModerate ? onLong : undefined} />
        )}
        ListEmptyComponent={!lane.online ? <Muted style={styles.connecting}>{t("live.connecting")}</Muted> : undefined}
      />
      {lane.notice && NOTICE[lane.notice] ? (
        <Pressable onPress={lane.clearNotice}>
          <Muted style={styles.notice}>{t(NOTICE[lane.notice]!)}</Muted>
        </Pressable>
      ) : null}

      {!lane.removed && !ended ? (
        <View style={styles.bar}>
          <TextInput
            style={styles.input}
            value={text}
            onChangeText={setText}
            placeholder={lane.canChat ? t("live.chatPlaceholder") : t("live.chatReadOnly")}
            placeholderTextColor={colors.muted}
            editable={lane.canChat && lane.online}
            onSubmitEditing={send}
            returnKeyType="send"
            maxLength={300}
          />
          <Pressable onPress={() => lane.react("heart")} hitSlop={6} accessibilityRole="button" accessibilityLabel={t("live.react")} style={styles.icon}>
            <Text style={styles.heart}>{LIVE_REACTIONS.heart}</Text>
          </Pressable>
          {b ? (
            <Pressable onPress={() => setSheet(true)} hitSlop={6} accessibilityRole="button" accessibilityLabel={t("live.gifts")} style={[styles.icon, styles.gift]}>
              <Ionicons name="gift" size={20} color="#fff" />
            </Pressable>
          ) : null}
        </View>
      ) : null}
      {b ? <GiftSheet broadcast={b} open={sheet} onClose={() => setSheet(false)} /> : null}
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  video: { backgroundColor: "#000", justifyContent: "center" },
  viewers: {
    position: "absolute",
    top: 8,
    left: 8,
    flexDirection: "row",
    alignItems: "center",
    gap: 4,
    backgroundColor: "rgba(0,0,0,0.5)",
    borderRadius: 999,
    paddingHorizontal: 8,
    paddingVertical: 2,
  },
  viewersText: { color: "#fff", fontFamily: fonts.bodyMedium, fontSize: 11 },
  info: { padding: space.lg, gap: space.md },
  goal: { position: "absolute", top: 34, left: 8 },
  chat: { flex: 1 },
  chatContent: { padding: space.md, gap: 6 },
  connecting: { textAlign: "center", padding: space.lg },
  line: { color: colors.text, fontFamily: fonts.body, fontSize: 14, lineHeight: 20 },
  giftLine: { color: "#f9a8d4" },
  author: { fontFamily: fonts.bodyBold, color: colors.accent },
  host: { color: "#f43f5e" },
  notice: { textAlign: "center", paddingVertical: 4 },
  bar: { flexDirection: "row", alignItems: "center", gap: space.sm, padding: space.sm, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.border },
  input: { flex: 1, color: colors.text, fontFamily: fonts.body, backgroundColor: colors.surface, borderRadius: radius.pill, paddingHorizontal: space.md, paddingVertical: 8 },
  icon: { width: 38, height: 38, borderRadius: 19, alignItems: "center", justifyContent: "center" },
  heart: { fontSize: 20 },
  gift: { backgroundColor: "#f43f5e" },
});
