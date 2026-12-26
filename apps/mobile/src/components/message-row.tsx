/**
 * One message in the chat list. Memoized on the message object (the merge
 * keeps unchanged messages identical), so a new message re-renders only
 * itself and its neighbour's grouping, never the whole list.
 */
import { memo } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import type { MessageWire, ProfileWire } from "@glitch/client/messaging/wire";
import { emojiFromKey } from "@glitch/client/messaging/live-mappers";
import { shortTime, t } from "@/i18n";
import { colors, fonts, radius, space } from "@/theme";
import { Attachments } from "./attachments";
import { Avatar } from "./avatar";
import { DecoratedAvatar, NameTag } from "./decorated-avatar";
import { FirstMessageBurst } from "./fx-host";
import { MessageSticker } from "./sticker";

const MENTION = /<@([0-9a-f-]{36})>/gi;

/** Shows `<@uuid>` mentions as @handle (falls back to @someone). */
export function renderBody(body: string, profile: (id: string) => ProfileWire | undefined): string {
  return body.replace(MENTION, (_, id: string) => `@${profile(id)?.handle ?? "someone"}`);
}

/** Hidden by moderation: only its author and moderators still get the text. */
export const isHidden = (m: MessageWire) => !m.deleted && !!m.moderation_state && m.moderation_state !== "VISIBLE";

type Props = {
  msg: MessageWire;
  /** First of a run by the same author (shows avatar, name and time). */
  head: boolean;
  author: ProfileWire | undefined;
  profileOf: (id: string) => ProfileWire | undefined;
  onLongPress: (m: MessageWire) => void;
  onReact: (m: MessageWire, emoji: string, add: boolean) => void;
  /** Opens the message's thread (absent inside a thread). */
  onOpenThread?: (m: MessageWire) => void;
  /** Opens the author's profile. */
  onPressAuthor?: (authorId: string) => void;
};

export const MessageRow = memo(function MessageRow({ msg: m, head, author, profileOf, onLongPress, onReact, onOpenThread, onPressAuthor }: Props) {
  const pending = m.id.startsWith("pending:");
  const name = author?.displayName ?? (m.kind === "SYSTEM" ? "GLITCH" : "…");
  return (
    <Pressable
      onLongPress={pending || m.deleted ? undefined : () => onLongPress(m)}
      delayLongPress={300}
      style={[styles.row, head && styles.rowHead]}
      accessibilityHint={pending ? t("chat.sending") : undefined}
    >
      <View style={styles.gutter}>
        {head ? (
          <Pressable
            onPress={m.author_id && onPressAuthor ? () => onPressAuthor(m.author_id!) : undefined}
            accessibilityRole={onPressAuthor ? "button" : undefined}
            accessibilityLabel={name}
          >
            <DecoratedAvatar userId={m.author_id} size={36}>
              <Avatar name={name} seed={author?.avatarSeed} size={36} />
            </DecoratedAvatar>
            <FirstMessageBurst messageId={m.id} size={36} />
          </Pressable>
        ) : null}
      </View>
      <View style={styles.content}>
        {head ? (
          <View style={styles.header}>
            <NameTag userId={m.author_id}>
              <Text style={styles.name} numberOfLines={1}>
                {name}
              </Text>
            </NameTag>
            <Text style={styles.time}>{shortTime(m.created_at)}</Text>
            {m.pinned ? <Text style={styles.time}>📌</Text> : null}
          </View>
        ) : null}
        {m.reply_to ? (
          <Text style={styles.reply} numberOfLines={1}>
            ↪ @{(m.reply_to.author_id && profileOf(m.reply_to.author_id)?.handle) || "…"} {m.reply_to.snippet ?? ""}
          </Text>
        ) : null}
        {m.deleted ? (
          <Text style={styles.deleted}>{t("chat.deleted")}</Text>
        ) : m.redacted ? (
          <Text style={styles.deleted}>{t("chat.hidden")}</Text>
        ) : (
          <Text style={[styles.body, pending && styles.pending]} selectable={!pending}>
            {m.body ? renderBody(m.body, profileOf) : ""}
            {m.edited_at ? <Text style={styles.edited}> {t("chat.edited")}</Text> : null}
          </Text>
        )}
        {isHidden(m) && !m.redacted ? <Text style={styles.hiddenNote}>{t("chat.hiddenVisibleToYou")}</Text> : null}
        {m.sticker && !m.deleted ? <MessageSticker sticker={m.sticker} /> : null}
        {m.attachments.length > 0 && !m.deleted ? <Attachments items={m.attachments} /> : null}
        {m.thread && onOpenThread ? (
          <Pressable onPress={() => onOpenThread(m)} hitSlop={6} accessibilityRole="button">
            <Text style={styles.thread}>💬 {t("thread.replies", { count: m.thread.reply_count })}</Text>
          </Pressable>
        ) : null}
        {m.reactions.length > 0 ? (
          <View style={styles.reactions}>
            {m.reactions.map((r) => (
              <Pressable
                key={r.emoji}
                onPress={() => onReact(m, r.emoji, !r.me)}
                style={[styles.reaction, r.me && styles.reactionMine]}
                accessibilityRole="button"
                accessibilityState={{ selected: r.me }}
                hitSlop={4}
              >
                <Text style={styles.reactionText}>
                  {emojiFromKey(r.emoji)} {r.count}
                </Text>
              </Pressable>
            ))}
          </View>
        ) : null}
      </View>
    </Pressable>
  );
});

const styles = StyleSheet.create({
  row: { flexDirection: "row", paddingHorizontal: space.md, paddingVertical: 2 },
  rowHead: { paddingTop: space.md },
  gutter: { width: 44 },
  content: { flex: 1, minWidth: 0 },
  header: { flexDirection: "row", alignItems: "baseline", gap: space.sm, marginBottom: 2 },
  name: { color: colors.text, fontFamily: fonts.bodyBold, fontSize: 15, flexShrink: 1 },
  time: { color: colors.muted, fontFamily: fonts.body, fontSize: 11 },
  body: { color: colors.text, fontFamily: fonts.body, fontSize: 15, lineHeight: 21 },
  pending: { opacity: 0.55 },
  edited: { color: colors.muted, fontSize: 11 },
  deleted: { color: colors.muted, fontFamily: fonts.body, fontStyle: "italic", fontSize: 14 },
  hiddenNote: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, marginTop: 2 },
  reply: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, marginBottom: 2 },
  meta: { color: colors.muted, fontFamily: fonts.bodyMedium, fontSize: 13, marginTop: 2 },
  thread: { color: colors.accent, fontFamily: fonts.bodyMedium, fontSize: 13, marginTop: 2 },
  reactions: { flexDirection: "row", flexWrap: "wrap", gap: 6, marginTop: 4 },
  reaction: {
    borderRadius: radius.pill,
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.surface,
    paddingHorizontal: 8,
    paddingVertical: 3,
  },
  reactionMine: { borderColor: colors.accent, backgroundColor: colors.surface2 },
  reactionText: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 13 },
});
