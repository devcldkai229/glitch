/**
 * Maps realtime frames to cache work. Pure and dependency-free (node --test).
 *
 * The server stays the source of truth: an event does not patch the cache
 * with its payload (it has no profiles, and edits/deletes need the server's
 * redaction rules). It marks the affected query stale; the connection
 * coalesces marks for ~250ms, so a burst of 20 messages costs one refetch
 * and an idle channel costs nothing (no polling).
 */

export type ServerFrame = { op: string; d?: unknown; ref?: string };

export type EventData = {
  event_id?: string;
  type: string;
  channel_id?: string;
  seq?: number | null;
  payload?: Record<string, unknown> | null;
};

/** A cache key family the app knows how to refresh. */
export type Invalidation =
  | { kind: "history"; channelId: string }
  | { kind: "pins"; channelId: string }
  | { kind: "thread"; threadId: string }
  | { kind: "threads"; channelId: string }
  | { kind: "shell" }
  | { kind: "notifications" }
  | { kind: "readStates" }
  | { kind: "workspace"; communityId: string }
  | { kind: "members"; communityId: string }
  // GL-ADR-031: friend lists/relations, and the DM inbox + unread badge.
  | { kind: "friends" }
  | { kind: "dms" };

/** Stable identity of an invalidation, for coalescing. */
export function invalidationKey(i: Invalidation): string {
  switch (i.kind) {
    case "history":
    case "pins":
    case "threads":
      return `${i.kind}:${i.channelId}`;
    case "thread":
      return `thread:${i.threadId}`;
    case "workspace":
    case "members":
      return `${i.kind}:${i.communityId}`;
    default:
      return i.kind;
  }
}

const str = (v: unknown): string | null => (typeof v === "string" && v ? v : null);

/** The cache work for one `ev` frame. */
export function routeEvent(ev: EventData): Invalidation[] {
  const p = ev.payload ?? {};
  const channelId = str(ev.channel_id) ?? str(p.channel_id);
  const communityId = str(p.community_id);
  const t = ev.type;
  const out: Invalidation[] = [];

  if (t.startsWith("message.") || t === "reaction.changed" || t === "attachment.scanned") {
    // A DM event arrives on the user stream: it carries direct_conversation_id
    // on create, and community_id null on edit/delete; it moves the inbox.
    if (str(p.direct_conversation_id) || (t.startsWith("message.") && "community_id" in p && p.community_id === null)) {
      out.push({ kind: "dms" });
    }
    const threadId = str(p.thread_id);
    if (threadId) {
      out.push({ kind: "thread", threadId });
      // Root message reply counters live in the channel history.
      if (channelId) out.push({ kind: "history", channelId });
    } else if (channelId) {
      out.push({ kind: "history", channelId });
      // New or removed messages move the channel list's unread counters.
      if (t === "message.created" || t === "message.deleted" || t === "message.author_purged") out.push({ kind: "readStates" });
    }
    if ((t === "message.pinned" || t === "message.unpinned" || (t === "message.deleted" && p.was_pinned)) && channelId) {
      out.push({ kind: "pins", channelId });
    }
    return out;
  }
  if (t.startsWith("thread.")) {
    if (channelId) out.push({ kind: "threads", channelId }, { kind: "history", channelId });
    const threadId = str(p.thread_id) ?? str(p.id);
    if (threadId) out.push({ kind: "thread", threadId });
    return out;
  }
  if (t === "read_cursor.advanced") return [{ kind: "readStates" }, { kind: "dms" }];
  if (t.startsWith("identity.friend.")) return [{ kind: "friends" }];
  if (t === "notification.created" || t === "notification.read") {
    return [{ kind: "shell" }, { kind: "notifications" }];
  }
  if (t.startsWith("member.")) {
    if (communityId) out.push({ kind: "members", communityId }, { kind: "workspace", communityId });
    out.push({ kind: "shell" });
    return out;
  }
  if (t.startsWith("channel.") || t.startsWith("category.") || t.startsWith("role.") || t.startsWith("community.")) {
    if (communityId) out.push({ kind: "workspace", communityId });
    if (t.startsWith("community.")) out.push({ kind: "shell" });
    return out;
  }
  if (t === "entitlement.changed" || t === "subscription.changed") return [{ kind: "shell" }];
  return out;
}

/** Cache work for a `resync` frame. */
export function routeResync(d: Record<string, unknown>): Invalidation[] {
  const channelId = str(d.channel_id);
  if (channelId) return [{ kind: "history", channelId }, { kind: "pins", channelId }];
  if (d.scope === "user") {
    return [{ kind: "readStates" }, { kind: "shell" }, { kind: "notifications" }, { kind: "friends" }, { kind: "dms" }];
  }
  const communityId = str(d.community_id);
  if (d.scope === "community" && communityId) return [{ kind: "workspace", communityId }, { kind: "members", communityId }];
  return [];
}

/** Full-jitter exponential backoff (ms) for reconnect attempt n (0-based). */
export function backoffMs(attempt: number, random: () => number = Math.random, baseMs = 1_000, maxMs = 30_000): number {
  const cap = Math.min(maxMs, baseMs * 2 ** Math.min(attempt, 10));
  return Math.floor(random() * cap);
}

/** What to do after the socket closed with `code`. */
export function closeAction(code: number): "refresh-session" | "reconnect" | "stop" {
  if (code === 4401) return "refresh-session"; // token expired: get a new ticket after a session refresh
  if (code === 1000) return "stop";
  return "reconnect"; // 1001 drain, 1006 network, 1011 authz down, 4008 slow consumer, 4429 overloaded
}

/** Minimum wait (ms) a 4429 close asks for ("retry_after=<seconds>"), else 0. */
export function retryAfterMs(code: number, reason: string): number {
  if (code !== 4429) return 0;
  const m = /^retry_after=(\d{1,3})$/.exec(reason);
  return m ? Number(m[1]) * 1_000 : 5_000;
}
