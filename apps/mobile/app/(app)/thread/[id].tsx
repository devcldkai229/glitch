/**
 * A thread: its root message (from the channel list when loaded), the
 * replies oldest first, and a composer. Realtime `thread:<id>` events
 * refetch it (lib/realtime-plan.ts). Locked or archived threads are read-only.
 */
import { FlashList } from "@shopify/flash-list";
import { useQuery } from "@tanstack/react-query";
import * as Crypto from "expo-crypto";
import * as Haptics from "expo-haptics";
import { Stack, useLocalSearchParams } from "expo-router";
import { useCallback, useMemo, useState } from "react";
import { Alert, StyleSheet, View } from "react-native";
import { KeyboardAvoidingView } from "react-native-keyboard-controller";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import type { MessageWire, ProfilesWire, ThreadWire } from "@glitch/client/messaging/wire";
import { showActionSheet } from "@/components/action-sheet";
import { Composer } from "@/components/composer";
import { messageActions } from "@/components/message-actions";
import { MessageRow, renderBody } from "@/components/message-row";
import { ErrorRetry, Loading, Muted } from "@/components/ui";
import { t } from "@/i18n";
import { ApiError } from "@/lib/api";
import { messaging } from "@/lib/bff";
import type { ChannelHistory } from "@/lib/history-merge";
import { mergeProfiles, pendingMessage } from "@/lib/history-merge";
import { qk, queryClient } from "@/lib/query";
import { useFollowChannel } from "@/lib/realtime-provider";
import { isRunHead } from "@/lib/rows";
import { useAuth } from "@/lib/session";
import { colors, space } from "@/theme";

type ThreadData = { thread: ThreadWire; items: MessageWire[]; profiles: ProfilesWire; hasMore: boolean };
const QUICK_REACTIONS = ["👍", "❤️", "😂", "🎉"];

async function loadThread(threadId: string): Promise<ThreadData> {
  const items: MessageWire[] = [];
  let profiles: ProfilesWire = {};
  let after = 0;
  let thread: ThreadWire | null = null;
  // Threads are short: read up to 5 pages (500 replies) in one go.
  for (let i = 0; i < 5; i++) {
    const page = await messaging.threadReplies(threadId, after);
    thread = page.thread;
    items.push(...page.items);
    profiles = mergeProfiles(profiles, page.profiles);
    const last = page.items[page.items.length - 1];
    if (!page.has_more || !last) return { thread, items, profiles, hasMore: false };
    after = last.seq;
  }
  return { thread: thread!, items, profiles, hasMore: true };
}

export default function Thread() {
  const { id, channelId, title } = useLocalSearchParams<{ id: string; channelId: string; title?: string }>();
  const me = useAuth((s) => s.user?.id);
  const insets = useSafeAreaInsets();
  useFollowChannel(channelId);
  const key = useMemo(() => ["thread", id] as const, [id]);
  const q = useQuery({ queryKey: key, queryFn: () => loadThread(id), staleTime: 0 });
  const [replyTo, setReplyTo] = useState<{ id: string; label: string } | null>(null);

  const root = useMemo(() => {
    const rootId = q.data?.thread.root_message_id;
    const h = queryClient.getQueryData<ChannelHistory>(qk.history(channelId));
    return rootId ? h?.items.find((m) => m.id === rootId) : undefined;
  }, [q.data?.thread.root_message_id, channelId]);

  const profiles = q.data?.profiles;
  const profileOf = useCallback(
    (uid: string) => profiles?.[uid] ?? queryClient.getQueryData<ChannelHistory>(qk.history(channelId))?.profiles[uid],
    [profiles, channelId],
  );
  const rows = useMemo(() => (root ? [root, ...(q.data?.items ?? [])] : (q.data?.items ?? [])), [root, q.data?.items]);
  const open = q.data?.thread.state === "OPEN";

  const onReact = useCallback(
    (m: MessageWire, emoji: string, add: boolean) => {
      void Haptics.selectionAsync();
      void messaging
        .react(m.channel_id, m.id, emoji, add)
        .then(() => queryClient.invalidateQueries({ queryKey: key }))
        .catch(() => undefined);
    },
    [key],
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
          kind: "thread",
          profileOf,
          reply: open
            ? () => setReplyTo({ id: m.id, label: `@${(m.author_id && profileOf(m.author_id)?.handle) || "…"}: ${(m.body ?? "").slice(0, 60)}` })
            : undefined,
        }),
      });
    },
    [me, onReact, open, profileOf],
  );

  const onSend = useCallback(
    async (text: string) => {
      if (!me) return;
      const clientId = Crypto.randomUUID();
      const reply = replyTo?.id ?? null;
      setReplyTo(null);
      const last = q.data?.items[q.data.items.length - 1]?.seq ?? 0;
      queryClient.setQueryData<ThreadData>(key, (d) =>
        d ? { ...d, items: [...d.items, pendingMessage(channelId, clientId, me, text, last)] } : d,
      );
      try {
        await messaging.replyInThread(id, { client_message_id: clientId, body: text, format: "MARKDOWN", reply_to_id: reply });
      } catch (err) {
        Alert.alert(err instanceof ApiError && err.status === 403 ? t("chat.errors.forbidden") : t("chat.failed"));
        throw err;
      } finally {
        void queryClient.invalidateQueries({ queryKey: key });
      }
    },
    [channelId, id, key, me, q.data, replyTo],
  );

  const renderItem = useCallback(
    ({ item, index }: { item: MessageWire; index: number }) => (
      <MessageRow
        msg={item}
        head={index === 0 || isRunHead(rows[index - 1], item)}
        author={item.author_id ? profileOf(item.author_id) : undefined}
        profileOf={profileOf}
        onLongPress={onLongPress}
        onReact={onReact}
      />
    ),
    [rows, onLongPress, onReact, profileOf],
  );

  let body;
  if (q.isPending) body = <Loading />;
  else if (q.isError) body = <ErrorRetry onRetry={() => void q.refetch()} />;
  else
    body = (
      <FlashList
        data={rows}
        renderItem={renderItem}
        keyExtractor={(m) => m.id}
        maintainVisibleContentPosition={{ autoscrollToBottomThreshold: 0.15 }}
        ListEmptyComponent={<Muted style={styles.edge}>{t("thread.empty")}</Muted>}
        ListFooterComponent={q.data?.hasMore ? <Muted style={styles.edge}>{t("thread.more")}</Muted> : null}
        contentContainerStyle={{ paddingBottom: space.sm }}
        keyboardShouldPersistTaps="handled"
      />
    );

  return (
    <KeyboardAvoidingView behavior="padding" style={styles.flex}>
      <Stack.Screen options={{ title: q.data?.thread.name || t("thread.title"), headerBackTitle: title }} />
      <View style={styles.flex}>{body}</View>
      <View style={{ paddingBottom: insets.bottom }}>
        {q.data && !open ? (
          <Muted style={styles.edge}>{q.data.thread.state === "LOCKED" ? t("thread.locked") : t("thread.archived")}</Muted>
        ) : (
          <Composer
            placeholder={t("thread.placeholder")}
            replyTo={replyTo}
            onCancelReply={() => setReplyTo(null)}
            onSend={onSend}
            onTyping={() => undefined}
            allowFiles={false}
            disabled={!q.data}
          />
        )}
      </View>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  edge: { textAlign: "center", paddingVertical: space.lg },
});
