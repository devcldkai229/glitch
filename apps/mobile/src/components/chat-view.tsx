/**
 * The chat screen body for a channel or a DM (a DM id is its channel id).
 *
 * Smoothness:
 * - FlashList v2 with stable keys, two item types and memoized rows; content
 *   position is kept when older pages load at the top, and the list follows
 *   new messages only when the reader is already near the bottom.
 * - History is one merged list per channel (lib/history.ts): realtime adds
 *   messages by catch-up, never refetching the whole channel.
 * - Typing and the composer live in their own components, so neither
 *   re-renders the list.
 */
import { FlashList } from "@shopify/flash-list";
import * as Haptics from "expo-haptics";
import { useQuery } from "@tanstack/react-query";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, StyleSheet, Text, View } from "react-native";
import { useRouter } from "expo-router";
import { KeyboardAvoidingView } from "react-native-keyboard-controller";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import type { MessageWire, ProfileWire } from "@glitch/client/messaging/wire";
import { t } from "@/i18n";
import { ApiError } from "@/lib/api";
import { messaging } from "@/lib/bff";
import { EMPTY_HISTORY, lastSeq, mergeHistory } from "@/lib/history-merge";
import { onMessageSent } from "@/lib/fx";
import { editMessage, loadLatest, loadOlder, sendMessage, sendSticker } from "@/lib/history";
import { toWire, type StickerItem } from "@/lib/stickers";
import { qk, queryClient } from "@/lib/query";
import { useFollowChannel, useRealtime } from "@/lib/realtime-provider";
import { isRunHead } from "@/lib/rows";
import { useAuth } from "@/lib/session";
import { useTyping } from "@/lib/typing";
import { colors, fonts, space } from "@/theme";
import type { ReadyFile } from "@/lib/upload";
import { showActionSheet } from "./action-sheet";
import { Composer } from "./composer";
import { StickerPicker } from "./sticker";
import { messageActions } from "./message-actions";
import { MessageRow, renderBody } from "./message-row";
import { ConnectionBanner, ErrorRetry, Loading, Muted } from "./ui";

const QUICK_REACTIONS = ["👍", "❤️", "😂", "🎉"];

function sendError(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.status === 403) return t("chat.errors.forbidden");
    if (err.status === 429) return err.code === "slowmode" ? t("chat.errors.slowmode") : t("chat.errors.rate_limited");
  }
  return t("chat.failed");
}

function TypingLine({ channelId, profileOf, me }: { channelId: string; profileOf: (id: string) => ProfileWire | undefined; me?: string }) {
  const users = useTyping((s) => s.byChannel[channelId]);
  const ids = users ? Object.keys(users).filter((u) => u !== me) : [];
  if (ids.length === 0) return null;
  const label =
    ids.length === 1 ? t("chat.typing", { count: 1, name: profileOf(ids[0]!)?.displayName ?? "…" }) : t("chat.typing", { count: ids.length });
  return (
    <Text style={styles.typing} accessibilityLiveRegion="polite">
      {label}
    </Text>
  );
}

export function ChatView({ channelId, title, kind }: { channelId: string; title: string; kind: "channel" | "dm" }) {
  const me = useAuth((s) => s.user?.id);
  const insets = useSafeAreaInsets();
  const conn = useRealtime();
  useFollowChannel(kind === "channel" ? channelId : undefined); // DM events arrive on the user stream
  const router = useRouter();
  const [replyTo, setReplyTo] = useState<{ id: string; label: string } | null>(null);
  const [editing, setEditing] = useState<{ id: string; body: string; msg: MessageWire } | null>(null);

  const q = useQuery({
    queryKey: qk.history(channelId),
    queryFn: () => loadLatest(channelId),
    staleTime: 0,
    placeholderData: () => queryClient.getQueryData(qk.history(channelId)),
  });
  const history = q.data ?? EMPTY_HISTORY;
  const items = history.items;

  // mergeHistory keeps the same profiles object unless a profile changed, so
  // rows do not re-render on every new message.
  const profiles = history.profiles;
  const profileOf = useCallback((id: string) => profiles[id], [profiles]);

  // Mark read up to the newest message we have (once per new tail).
  const tail = lastSeq(history);
  useEffect(() => {
    if (tail >= 1 && Number.isInteger(tail)) void messaging.markRead(channelId, tail).catch(() => undefined);
  }, [channelId, tail]);

  const onReact = useCallback(
    (m: MessageWire, emoji: string, add: boolean) => {
      void Haptics.selectionAsync();
      // Optimistic: flip locally, the realtime window fixes counts.
      queryClient.setQueryData(qk.history(channelId), (h: typeof history | undefined) => {
        if (!h) return h;
        const has = m.reactions.find((r) => r.emoji === emoji);
        const reactions = has
          ? m.reactions
              .map((r) => (r.emoji === emoji ? { ...r, me: add, count: r.count + (add ? 1 : -1) } : r))
              .filter((r) => r.count > 0)
          : add
            ? [...m.reactions, { emoji, count: 1, me: true }]
            : m.reactions;
        return mergeHistory(h, [{ ...m, reactions, version: m.version }], undefined);
      });
      void messaging.react(channelId, m.id, emoji, add).catch(() => {
        void queryClient.invalidateQueries({ queryKey: qk.history(channelId) });
      });
    },
    [channelId],
  );

  const openThread = useCallback(
    async (m: MessageWire) => {
      try {
        const threadId = m.thread?.id ?? (await messaging.createThread(channelId, m.id)).id;
        router.push({ pathname: "/thread/[id]", params: { id: threadId, channelId, title } });
      } catch (err) {
        Alert.alert(err instanceof ApiError && err.status === 403 ? t("chat.errors.forbidden") : t("common.error"));
      }
    },
    [channelId, router, title],
  );

  const openAuthor = useCallback(
    (authorId: string) => {
      const handle = profileOf(authorId)?.handle;
      if (handle) router.push({ pathname: "/user/[handle]", params: { handle } });
    },
    [profileOf, router],
  );

  const onLongPress = useCallback(
    (m: MessageWire) => {
      void Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Light);
      showActionSheet({
        title: m.body ? renderBody(m.body, profileOf).slice(0, 120) : undefined,
        reactions: QUICK_REACTIONS.map((e) => {
          const mine = m.reactions.some((r) => r.emoji === e && r.me);
          return { emoji: e, mine, onPress: () => onReact(m, e, !mine) };
        }),
        actions: messageActions(m, {
          me,
          kind,
          profileOf,
          reply: () => {
            const author = m.author_id ? profileOf(m.author_id) : undefined;
            setEditing(null);
            setReplyTo({ id: m.id, label: `@${author?.handle ?? "…"}: ${(m.body ?? "").slice(0, 60)}` });
          },
          edit: () => {
            setReplyTo(null);
            setEditing({ id: m.id, body: m.body ?? "", msg: m });
          },
          thread: kind === "channel" ? () => void openThread(m) : undefined,
        }),
      });
    },
    [kind, me, onReact, openThread, profileOf],
  );

  const onSend = useCallback(
    async (text: string, files: ReadyFile[]) => {
      if (!me) return;
      if (editing) {
        const target = editing.msg;
        setEditing(null);
        if (text === (target.body ?? "")) return;
        try {
          await editMessage(channelId, target, text);
        } catch (err) {
          Alert.alert(err instanceof ApiError && err.status === 412 ? t("chat.errors.stale") : t("common.error"));
        }
        return;
      }
      const reply = replyTo?.id ?? null;
      setReplyTo(null);
      try {
        const id = await sendMessage(channelId, me, text, reply, files);
        if (kind === "channel") onMessageSent(channelId, id);
      } catch (err) {
        Alert.alert(sendError(err));
        throw err;
      }
    },
    [channelId, editing, kind, me, replyTo],
  );

  const [stickers, setStickers] = useState(false);
  const onSticker = useCallback(
    (s: StickerItem, packName?: string) => {
      if (!me) return;
      const reply = replyTo?.id ?? null;
      setReplyTo(null);
      sendSticker(channelId, me, toWire(s, packName), reply).then(
        (id) => {
          if (kind === "channel") onMessageSent(channelId, id);
        },
        (err: unknown) => Alert.alert(sendError(err)),
      );
    },
    [channelId, kind, me, replyTo],
  );

  const onTyping = useCallback(() => {
    if (kind === "channel") conn?.typing(channelId);
    else void messaging.typing(channelId).catch(() => undefined);
  }, [channelId, conn, kind]);

  const renderItem = useCallback(
    ({ item, index }: { item: MessageWire; index: number }) => {
      const head = isRunHead(items[index - 1], item);
      return (
        <MessageRow
          msg={item}
          head={head}
          author={item.author_id ? profileOf(item.author_id) : undefined}
          profileOf={profileOf}
          onLongPress={onLongPress}
          onReact={onReact}
          onOpenThread={kind === "channel" ? openThread : undefined}
          onPressAuthor={openAuthor}
        />
      );
    },
    [items, kind, onLongPress, onReact, openAuthor, openThread, profileOf],
  );

  const header = useMemo(
    () =>
      history.hasMoreBefore ? (
        <Muted style={styles.edge}>{items.length ? t("chat.loadingOlder") : ""}</Muted>
      ) : (
        <Muted style={styles.edge}>{t("chat.start")}</Muted>
      ),
    [history.hasMoreBefore, items.length],
  );

  let body;
  if (q.isPending && items.length === 0) body = <Loading />;
  else if (q.isError && items.length === 0) body = <ErrorRetry onRetry={() => void q.refetch()} />;
  else
    body = (
      <FlashList
        data={items}
        renderItem={renderItem}
        keyExtractor={(m) => m.id}
        getItemType={(m, i) => (isRunHead(items[i - 1], m) ? "head" : "cont")}
        maintainVisibleContentPosition={{ startRenderingFromBottom: true, autoscrollToBottomThreshold: 0.15 }}
        onStartReached={() => void loadOlder(channelId).catch(() => undefined)}
        onStartReachedThreshold={0.5}
        ListHeaderComponent={header}
        ListEmptyComponent={<Muted style={styles.edge}>{t("chat.empty")}</Muted>}
        keyboardDismissMode="interactive"
        keyboardShouldPersistTaps="handled"
        contentContainerStyle={{ paddingBottom: space.sm }}
      />
    );

  return (
    <KeyboardAvoidingView behavior="padding" style={styles.flex} keyboardVerticalOffset={0}>
      <ConnectionBanner />
      <View style={styles.flex}>{body}</View>
      <TypingLine channelId={channelId} profileOf={profileOf} me={me} />
      <View style={{ paddingBottom: insets.bottom }}>
        <Composer
          key={editing?.id ?? "new"}
          editing={editing}
          onCancelEdit={() => setEditing(null)}
          placeholder={kind === "dm" ? t("chat.placeholderDm", { name: title }) : t("chat.placeholder", { name: title })}
          replyTo={replyTo}
          onCancelReply={() => setReplyTo(null)}
          onSend={onSend}
          onTyping={onTyping}
          onSticker={() => setStickers(true)}
        />
        <StickerPicker open={stickers} onClose={() => setStickers(false)} onPick={onSticker} />
      </View>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  edge: { textAlign: "center", paddingVertical: space.lg },
  typing: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, paddingHorizontal: space.lg, paddingBottom: 2 },
});
