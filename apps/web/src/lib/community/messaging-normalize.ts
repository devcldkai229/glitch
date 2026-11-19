/**
 * Normalize fixture messages for Messaging UI preview:
 * assign seq, client ids, versions; build threads + lastReadSeq.
 */

import type {
  CommunityWorkspaceBundle,
  MessagingEntitlement,
  SampleMessage,
  SampleThread,
  SampleThreadReply,
} from "../../data/community/types";

/** Leaf constant — keep in sync with DEFAULT_MESSAGING_ENTITLEMENT in types.ts */
const DEFAULT_MESSAGING_ENTITLEMENT: MessagingEntitlement = {
  maxBodyChars: 4000,
  maxAttachments: 10,
  maxAttachmentBytes: 8 * 1024 * 1024,
  maxEmojiKeys: 20,
};

export function normalizeWorkspaceBundle(
  bundle: CommunityWorkspaceBundle,
): CommunityWorkspaceBundle {
  const byChannel = new Map<string, SampleMessage[]>();
  for (const m of bundle.messages) {
    const list = byChannel.get(m.channelId) ?? [];
    list.push(m);
    byChannel.set(m.channelId, list);
  }

  const messages: SampleMessage[] = [];
  const lastReadSeq: Record<string, number> = {
    ...(bundle.lastReadSeq ?? {}),
  };

  for (const [channelId, list] of byChannel) {
    const sorted = [...list].sort((a, b) =>
      a.createdAt.localeCompare(b.createdAt),
    );
    let seq = 0;
    let unreadAt: number | null = null;
    for (const m of sorted) {
      seq += 1;
      const normalized: SampleMessage = {
        ...m,
        seq: m.seq ?? seq,
        clientMessageId: m.clientMessageId ?? `cli-${m.id}`,
        kind: m.kind ?? "USER",
        format: m.format ?? "PLAIN",
        status: m.status ?? "ACTIVE",
        version: m.version ?? 1,
        contentRevision: m.contentRevision ?? 1,
        editedAt: m.editedAt ?? null,
        deletedAt: m.deletedAt ?? null,
        threadRootId: m.threadRootId ?? null,
        sendState: m.sendState ?? "LOCAL",
        moderationState: m.moderationState ?? "VISIBLE",
      };
      if (m.isUnreadBoundary && unreadAt === null) {
        unreadAt = (normalized.seq ?? seq) - 1;
      }
      messages.push(normalized);
    }
    if (lastReadSeq[channelId] === undefined) {
      lastReadSeq[channelId] =
        unreadAt !== null ? Math.max(0, unreadAt) : seq;
    }
  }

  // Thread replies get seq after roots in same channel for gap demos
  const threadReplies: SampleThreadReply[] = bundle.threadReplies.map(
    (r, i) => ({
      ...r,
      seq: r.seq ?? 10_000 + i,
      clientMessageId: r.clientMessageId ?? `cli-tr-${r.id}`,
      sendState: r.sendState ?? "LOCAL",
    }),
  );

  const threads =
    bundle.threads && bundle.threads.length > 0
      ? bundle.threads
      : deriveThreads(messages, threadReplies);

  return {
    ...bundle,
    messages,
    threadReplies,
    threads,
    lastReadSeq,
    entitlement: bundle.entitlement ?? DEFAULT_MESSAGING_ENTITLEMENT,
  };
}

function deriveThreads(
  messages: SampleMessage[],
  replies: SampleThreadReply[],
): SampleThread[] {
  return messages
    .filter((m) => (m.threadReplyCount ?? 0) > 0)
    .map((m) => {
      const count = replies.filter((r) => r.parentMessageId === m.id).length;
      const last = replies
        .filter((r) => r.parentMessageId === m.id)
        .sort((a, b) => (a.seq ?? 0) - (b.seq ?? 0))
        .at(-1);
      return {
        id: `thread-${m.id}`,
        channelId: m.channelId,
        rootMessageId: m.id,
        name: m.body.slice(0, 48) || "Thread",
        state: "OPEN" as const,
        replyCount: Math.max(count, m.threadReplyCount ?? 0),
        lastReplySeq: last?.seq ?? m.seq ?? 0,
        createdById: m.authorId,
      };
    });
}

/** Approximate unread for sidebar: last_seq − last_read_seq, capped display separately. */
export function approximateUnread(
  lastSeq: number,
  lastReadSeq: number,
): number {
  return Math.max(0, lastSeq - lastReadSeq);
}

export function unreadBadgeLabel(n: number): string {
  if (n <= 0) return "";
  if (n > 99) return "99+";
  return String(n);
}

export function mainTimelineMessages(
  messages: SampleMessage[],
  channelId: string,
): SampleMessage[] {
  return messages
    .filter(
      (m) =>
        m.channelId === channelId &&
        (m.threadRootId === null || m.threadRootId === undefined),
    )
    .sort((a, b) => (a.seq ?? 0) - (b.seq ?? 0));
}

export function channelLastSeq(
  messages: SampleMessage[],
  channelId: string,
): number {
  let max = 0;
  for (const m of messages) {
    if (m.channelId === channelId && (m.seq ?? 0) > max) max = m.seq ?? 0;
  }
  return max;
}
