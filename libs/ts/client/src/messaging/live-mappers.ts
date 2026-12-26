/**
 * Live Messaging wire → workspace presentation types (SampleMessage, …) so the
 * existing chat components render server data unchanged.
 * Leaf module: type-only imports (node --test runs it directly).
 */

import type {
  MessageModerationState,
  SampleAttachment,
  SampleMessage,
  SampleReaction,
  SampleThread,
  SampleThreadReply,
  WorkspaceMember,
} from "../community/types.ts";
import type {
  AttachmentWire,
  MessageWire,
  ProfilesWire,
  ThreadWire,
} from "./wire.ts";
import { wireToSticker } from "./wire.ts";

/** "u:👍" → "👍"; other namespaces (custom, pack) stay as their full key. */
export function emojiFromKey(key: string): string {
  return key.startsWith("u:") ? key.slice(2) : key;
}

function sizeLabel(bytes: number): string {
  if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  if (bytes >= 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${bytes} B`;
}

const SCAN_STATES = new Set(["PENDING", "CLEAN", "QUARANTINED", "FAILED"]);

/**
 * Attachments carry no URL: Messaging #25 signs a short-lived one on demand,
 * so the renderer keeps the asset id (images preview, files download).
 */
export function wireToAttachment(a: AttachmentWire): SampleAttachment {
  const scan = SCAN_STATES.has(a.scan_state)
    ? (a.scan_state as "PENDING" | "CLEAN" | "QUARANTINED" | "FAILED")
    : "PENDING";
  return {
    id: a.id,
    kind: "file",
    filename: a.filename,
    sizeLabel: sizeLabel(a.size),
    scanState: scan,
    assetId: a.id,
    mime: a.content_type,
    width: a.width,
    height: a.height,
  };
}

export function wireToReactions(rs: MessageWire["reactions"]): SampleReaction[] {
  return rs.map((r) => ({ emoji: emojiFromKey(r.emoji), count: r.count, me: r.me }));
}

function moderationOf(m: MessageWire): MessageModerationState {
  return m.moderation_state === "RESTRICTED" || m.moderation_state === "PENDING" ? m.moderation_state : "VISIBLE";
}

/** Timeline or thread-reply message → SampleMessage. */
export function wireToSampleMessage(m: MessageWire, threadRootId: string | null = null): SampleMessage {
  return {
    id: m.id,
    channelId: m.channel_id,
    authorId: m.author_id ?? "",
    body: m.body ?? "",
    createdAt: m.created_at,
    reactions: wireToReactions(m.reactions),
    attachments: m.attachments.map(wireToAttachment),
    sticker: m.deleted ? null : wireToSticker(m.sticker),
    pinned: m.pinned,
    threadReplyCount: m.thread?.reply_count ?? 0,
    seq: m.seq,
    kind: m.kind === "SYSTEM" || m.kind === "BOT" ? m.kind : "USER",
    format: m.format === "MARKDOWN" ? "MARKDOWN" : "PLAIN",
    status: m.deleted ? "DELETED" : "ACTIVE",
    version: m.version,
    editedAt: m.edited_at,
    deletedAt: m.deleted ? m.created_at : null,
    replyTo: m.reply_to
      ? {
          id: m.reply_to.id,
          seq: m.reply_to.seq,
          authorId: m.reply_to.author_id ?? "",
          excerpt: m.reply_to.snippet ?? "",
        }
      : null,
    threadRootId,
    sendState: undefined,
    moderationState: moderationOf(m),
    redacted: Boolean(m.redacted),
  };
}

export function wireToThreadReply(m: MessageWire, rootMessageId: string): SampleThreadReply {
  return {
    id: m.id,
    parentMessageId: rootMessageId,
    authorId: m.author_id ?? "",
    body: m.deleted ? "" : (m.body ?? ""),
    createdAt: m.created_at,
    reactions: wireToReactions(m.reactions),
    seq: m.seq,
    // Threads render stickers and attachments like the main timeline.
    sticker: m.deleted ? null : wireToSticker(m.sticker),
    attachments: m.deleted ? [] : m.attachments.map(wireToAttachment),
    moderationState: moderationOf(m),
    redacted: Boolean(m.redacted),
  };
}

export function wireToSampleThread(t: ThreadWire): SampleThread {
  return {
    id: t.id,
    channelId: t.channel_id,
    rootMessageId: t.root_message_id,
    name: t.name ?? "",
    state: t.state,
    replyCount: t.reply_count,
    lastReplySeq: t.last_reply_seq ?? 0,
    createdById: t.created_by,
    version: t.version,
  };
}

function lettermarkOf(displayName: string, handle: string): string {
  const src = (displayName || handle || "?").trim();
  const parts = src.split(/\s+/).filter(Boolean);
  const letters = parts.length >= 2 ? parts[0][0] + parts[1][0] : src.slice(0, 2);
  return letters.toUpperCase();
}

export function profilesToMembers(profiles: ProfilesWire, communityId: string): WorkspaceMember[] {
  return Object.entries(profiles).map(([id, p]) => ({
    id,
    communityId,
    displayName: p.displayName || p.handle || "Member",
    handle: p.handle,
    roleLabel: "",
    lettermark: p.lettermark || lettermarkOf(p.displayName, p.handle),
    avatarSeed: p.avatarSeed ?? null,
  }));
}

/** Upsert members by id (server profiles win over placeholders). */
export function mergeMembers(existing: WorkspaceMember[], incoming: WorkspaceMember[]): WorkspaceMember[] {
  if (incoming.length === 0) return existing;
  const byId = new Map(existing.map((m) => [m.id, m]));
  for (const m of incoming) byId.set(m.id, { ...byId.get(m.id), ...m });
  return [...byId.values()];
}

/**
 * Merge server messages of one channel into the bundle list:
 * server rows replace by id; local optimistic rows (sendState PENDING/FAILED)
 * are kept until their send resolves; other channels are untouched.
 */
export function mergeChannelMessages(
  existing: SampleMessage[],
  channelId: string,
  incoming: SampleMessage[],
): SampleMessage[] {
  const byId = new Map<string, SampleMessage>();
  const others: SampleMessage[] = [];
  for (const m of existing) {
    if (m.channelId !== channelId) others.push(m);
    else byId.set(m.id, m);
  }
  for (const m of incoming) {
    const prev = byId.get(m.id);
    // Keep the newest version (polling may return a page older than a local edit result).
    if (!prev || (prev.version ?? 0) <= (m.version ?? 0) || prev.sendState) byId.set(m.id, m);
  }
  const channel = [...byId.values()].sort((a, b) => {
    const sa = a.seq ?? Number.MAX_SAFE_INTEGER;
    const sb = b.seq ?? Number.MAX_SAFE_INTEGER;
    return sa === sb ? a.createdAt.localeCompare(b.createdAt) : sa - sb;
  });
  return [...others, ...channel];
}

/** Replace one thread's replies (server order is seq ASC). Local pending replies are kept. */
export function mergeThreadReplies(
  existing: SampleThreadReply[],
  rootMessageId: string,
  incoming: SampleThreadReply[],
): SampleThreadReply[] {
  const ids = new Set(incoming.map((r) => r.id));
  const keep = existing.filter(
    (r) => r.parentMessageId !== rootMessageId || (r.sendState && !ids.has(r.id)),
  );
  return [...keep, ...incoming];
}

export function upsertThread(existing: SampleThread[] | undefined, t: SampleThread): SampleThread[] {
  const list = existing ?? [];
  const idx = list.findIndex((x) => x.id === t.id || x.rootMessageId === t.rootMessageId);
  if (idx < 0) return [...list, t];
  const next = list.slice();
  next[idx] = t;
  return next;
}
