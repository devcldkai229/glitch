/**
 * Pure in-memory Messaging preview mutations (CE02). Not Messaging Service.
 */

import type {
  AttachmentDraft,
  CommunityWorkspaceBundle,
  MessagingEntitlement,
  SampleMessage,
  SampleThread,
  SampleThreadReply,
  ThreadState,
} from "../../data/community/types";

const MAX_EMOJI = 20;

/** Leaf constant — keep in sync with types.ts / messaging-normalize.ts */
const DEFAULT_MESSAGING_ENTITLEMENT: MessagingEntitlement = {
  maxBodyChars: 4000,
  maxAttachments: 10,
  maxAttachmentBytes: 8 * 1024 * 1024,
  maxEmojiKeys: 20,
};

function newId(prefix: string): string {
  return `${prefix}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
}

function ent(bundle: CommunityWorkspaceBundle) {
  return bundle.entitlement ?? DEFAULT_MESSAGING_ENTITLEMENT;
}

/** Local copy so this module stays a node:test leaf (no sibling value imports). */
function channelLastSeq(
  messages: SampleMessage[],
  channelId: string,
): number {
  let max = 0;
  for (const m of messages) {
    if (m.channelId === channelId && (m.seq ?? 0) > max) max = m.seq ?? 0;
  }
  return max;
}

export type SendMessageInput = {
  channelId: string;
  authorId: string;
  body: string;
  clientMessageId: string;
  replyToId?: string | null;
  threadRootId?: string | null;
  attachments?: SampleMessage["attachments"];
  /** Demo: start as PENDING then caller may fail/retry */
  pending?: boolean;
  fail?: boolean;
};

export function sendMessage(
  bundle: CommunityWorkspaceBundle,
  input: SendMessageInput,
): { bundle: CommunityWorkspaceBundle; message?: SampleMessage; error?: string } {
  const e = ent(bundle);
  const body = input.body.trim();
  if (!body && !(input.attachments?.length)) {
    return { bundle, error: "Message body required." };
  }
  if (body.length > e.maxBodyChars) {
    return { bundle, error: `Max ${e.maxBodyChars} characters.` };
  }
  if ((input.attachments?.length ?? 0) > e.maxAttachments) {
    return { bundle, error: `Max ${e.maxAttachments} attachments.` };
  }

  const existing = bundle.messages.find(
    (m) =>
      m.channelId === input.channelId &&
      m.authorId === input.authorId &&
      m.clientMessageId === input.clientMessageId,
  );
  if (existing) {
    return { bundle, message: existing };
  }

  const nextSeq = channelLastSeq(bundle.messages, input.channelId) + 1;
  let replyTo: SampleMessage["replyTo"] = null;
  if (input.replyToId) {
    const parent = bundle.messages.find((m) => m.id === input.replyToId);
    if (parent) {
      replyTo = {
        id: parent.id,
        seq: parent.seq ?? 0,
        authorId: parent.authorId,
        excerpt: parent.body.slice(0, 120),
      };
    }
  }

  const message: SampleMessage = {
    id: newId("msg"),
    channelId: input.channelId,
    authorId: input.authorId,
    body,
    createdAt: new Date().toISOString(),
    reactions: [],
    attachments: input.attachments ?? [],
    seq: nextSeq,
    clientMessageId: input.clientMessageId,
    kind: "USER",
    format: "PLAIN",
    status: "ACTIVE",
    version: 1,
    contentRevision: 1,
    editedAt: null,
    deletedAt: null,
    replyTo,
    threadRootId: input.threadRootId ?? null,
    sendState: input.fail ? "FAILED" : input.pending ? "PENDING" : "LOCAL",
    moderationState: "VISIBLE",
  };

  let messages = [...bundle.messages, message];
  let threadReplies = bundle.threadReplies;
  let threads = [...(bundle.threads ?? [])];

  if (input.threadRootId) {
    const reply: SampleThreadReply = {
      id: message.id,
      parentMessageId: input.threadRootId,
      authorId: input.authorId,
      body,
      createdAt: message.createdAt,
      reactions: [],
      seq: nextSeq,
      clientMessageId: input.clientMessageId,
      sendState: message.sendState,
    };
    threadReplies = [...threadReplies, reply];
    threads = threads.map((t) =>
      t.rootMessageId === input.threadRootId
        ? {
            ...t,
            replyCount: t.replyCount + 1,
            lastReplySeq: nextSeq,
          }
        : t,
    );
    messages = messages.map((m) =>
      m.id === input.threadRootId
        ? { ...m, threadReplyCount: (m.threadReplyCount ?? 0) + 1 }
        : m,
    );
  }

  return {
    bundle: { ...bundle, messages, threadReplies, threads },
    message,
  };
}

export function retrySend(
  bundle: CommunityWorkspaceBundle,
  messageId: string,
): CommunityWorkspaceBundle {
  return {
    ...bundle,
    messages: bundle.messages.map((m) =>
      m.id === messageId && m.sendState === "FAILED"
        ? { ...m, sendState: "LOCAL" }
        : m,
    ),
  };
}

export function markSendFailed(
  bundle: CommunityWorkspaceBundle,
  messageId: string,
): CommunityWorkspaceBundle {
  return {
    ...bundle,
    messages: bundle.messages.map((m) =>
      m.id === messageId ? { ...m, sendState: "FAILED" as const } : m,
    ),
  };
}

export function editMessage(
  bundle: CommunityWorkspaceBundle,
  messageId: string,
  body: string,
  expectedVersion: number,
): { bundle: CommunityWorkspaceBundle; error?: string; conflict?: boolean } {
  const e = ent(bundle);
  if (body.trim().length > e.maxBodyChars) {
    return { bundle, error: `Max ${e.maxBodyChars} characters.` };
  }
  const msg = bundle.messages.find((m) => m.id === messageId);
  if (!msg) return { bundle, error: "Message not found." };
  if (msg.status === "DELETED") return { bundle, error: "Cannot edit deleted message." };
  if ((msg.version ?? 1) !== expectedVersion) {
    return { bundle, conflict: true, error: "Version conflict (local demo)." };
  }
  const now = new Date().toISOString();
  const rev = (msg.contentRevision ?? 1) + 1;
  return {
    bundle: {
      ...bundle,
      messages: bundle.messages.map((m) =>
        m.id === messageId
          ? {
              ...m,
              body: body.trim(),
              editedAt: now,
              contentRevision: rev,
              version: (m.version ?? 1) + 1,
              revisions: [
                ...(m.revisions ?? []),
                { revision: rev - 1, body: msg.body, editedAt: now },
              ],
            }
          : m,
      ),
    },
  };
}

export function deleteMessage(
  bundle: CommunityWorkspaceBundle,
  messageId: string,
): CommunityWorkspaceBundle {
  const now = new Date().toISOString();
  return {
    ...bundle,
    messages: bundle.messages.map((m) =>
      m.id === messageId
        ? {
            ...m,
            status: "DELETED" as const,
            body: "",
            deletedAt: now,
            attachments: [],
            reactions: [],
            version: (m.version ?? 1) + 1,
          }
        : m,
    ),
  };
}

export function toggleReactionCap(
  bundle: CommunityWorkspaceBundle,
  messageId: string,
  emoji: string,
): { bundle: CommunityWorkspaceBundle; error?: string } {
  const msg = bundle.messages.find((m) => m.id === messageId);
  if (!msg || msg.status === "DELETED") return { bundle };
  const existing = msg.reactions.find((r) => r.emoji === emoji);
  if (!existing && msg.reactions.length >= MAX_EMOJI) {
    return { bundle, error: `Max ${MAX_EMOJI} emoji keys.` };
  }
  const messages = bundle.messages.map((m) => {
    if (m.id !== messageId) return m;
    if (!existing) {
      return {
        ...m,
        reactions: [...m.reactions, { emoji, count: 1, me: true }],
      };
    }
    if (existing.me) {
      const nextCount = existing.count - 1;
      return {
        ...m,
        reactions:
          nextCount <= 0
            ? m.reactions.filter((r) => r.emoji !== emoji)
            : m.reactions.map((r) =>
                r.emoji === emoji
                  ? { ...r, count: nextCount, me: false }
                  : r,
              ),
      };
    }
    return {
      ...m,
      reactions: m.reactions.map((r) =>
        r.emoji === emoji ? { ...r, count: r.count + 1, me: true } : r,
      ),
    };
  });
  return { bundle: { ...bundle, messages } };
}

export function setPinned(
  bundle: CommunityWorkspaceBundle,
  messageId: string,
  pinned: boolean,
): CommunityWorkspaceBundle {
  return {
    ...bundle,
    messages: bundle.messages.map((m) =>
      m.id === messageId ? { ...m, pinned } : m,
    ),
  };
}

export function openThread(
  bundle: CommunityWorkspaceBundle,
  rootMessageId: string,
  name?: string,
): CommunityWorkspaceBundle {
  const root = bundle.messages.find((m) => m.id === rootMessageId);
  if (!root) return bundle;
  const threads = [...(bundle.threads ?? [])];
  if (threads.some((t) => t.rootMessageId === rootMessageId)) return bundle;
  const thread: SampleThread = {
    id: newId("thread"),
    channelId: root.channelId,
    rootMessageId,
    name: name?.trim() || root.body.slice(0, 48) || "Thread",
    state: "OPEN",
    replyCount: 0,
    lastReplySeq: root.seq ?? 0,
    createdById: root.authorId,
  };
  return {
    ...bundle,
    threads: [...threads, thread],
    messages: bundle.messages.map((m) =>
      m.id === rootMessageId
        ? { ...m, threadReplyCount: m.threadReplyCount ?? 0 }
        : m,
    ),
  };
}

export function patchThreadState(
  bundle: CommunityWorkspaceBundle,
  rootMessageId: string,
  state: ThreadState,
): CommunityWorkspaceBundle {
  return {
    ...bundle,
    threads: (bundle.threads ?? []).map((t) =>
      t.rootMessageId === rootMessageId ? { ...t, state } : t,
    ),
  };
}

export function markRead(
  bundle: CommunityWorkspaceBundle,
  channelId: string,
  seq: number,
): CommunityWorkspaceBundle {
  const prev = bundle.lastReadSeq?.[channelId] ?? 0;
  if (seq < prev) return bundle;
  return {
    ...bundle,
    lastReadSeq: { ...(bundle.lastReadSeq ?? {}), [channelId]: seq },
    channels: bundle.channels.map((ch) =>
      ch.id === channelId
        ? {
            ...ch,
            unread: channelLastSeq(bundle.messages, channelId) > seq,
          }
        : ch,
    ),
  };
}

export function validateAttachmentDraft(
  bundle: CommunityWorkspaceBundle,
  draft: Pick<AttachmentDraft, "sizeBytes">,
  currentCount: number,
): string | null {
  const e = ent(bundle);
  if (currentCount >= e.maxAttachments) {
    return `Max ${e.maxAttachments} attachments.`;
  }
  if (draft.sizeBytes > e.maxAttachmentBytes) {
    return `File too large (max ${Math.round(e.maxAttachmentBytes / (1024 * 1024))} MB).`;
  }
  return null;
}

/** In-memory “older page” prepend for local preview scrolling demos. */
export function prependOlderPage(
  bundle: CommunityWorkspaceBundle,
  channelId: string,
  authorId: string,
): CommunityWorkspaceBundle {
  const channelMsgs = bundle.messages.filter((m) => m.channelId === channelId);
  const minSeq = channelMsgs.reduce(
    (min, m) => Math.min(min, m.seq ?? Number.MAX_SAFE_INTEGER),
    Number.MAX_SAFE_INTEGER,
  );
  const nextSeq = Number.isFinite(minSeq) && minSeq < Number.MAX_SAFE_INTEGER
    ? Math.max(1, minSeq - 1)
    : 1;
  const oldest = channelMsgs.sort((a, b) =>
    a.createdAt.localeCompare(b.createdAt),
  )[0];
  const createdAt = oldest
    ? new Date(new Date(oldest.createdAt).getTime() - 3_600_000).toISOString()
    : new Date().toISOString();
  const message: SampleMessage = {
    id: newId("msg-older"),
    channelId,
    authorId,
    body: "Earlier context loaded from the local fixture page (not a server history fetch).",
    createdAt,
    reactions: [],
    attachments: [],
    seq: nextSeq,
    clientMessageId: newId("cli-older"),
    kind: "USER",
    format: "PLAIN",
    status: "ACTIVE",
    version: 1,
    contentRevision: 1,
    editedAt: null,
    deletedAt: null,
    threadRootId: null,
    sendState: "LOCAL",
    moderationState: "VISIBLE",
  };
  return {
    ...bundle,
    messages: [message, ...bundle.messages],
  };
}

export function actorMemberId(
  bundle: CommunityWorkspaceBundle,
  persona: string,
): string {
  // Live Messaging: the signed-in user is the actor, never a persona fixture.
  if (bundle.actorId) return bundle.actorId;
  if (persona === "owner") {
    return (
      bundle.members.find((m) => m.roleLabel === "Owner")?.id ??
      bundle.members[0]?.id ??
      "wm-demo"
    );
  }
  if (persona === "moderator") {
    return (
      bundle.members.find((m) => m.roleLabel === "Moderator")?.id ??
      bundle.members[0]?.id ??
      "wm-demo"
    );
  }
  return (
    bundle.members.find((m) => m.roleLabel === "Member" || !m.roleLabel)?.id ??
    bundle.members[0]?.id ??
    "wm-demo"
  );
}
