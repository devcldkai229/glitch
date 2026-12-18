/**
 * Channel history as the phone keeps it: one ascending list per channel,
 * merged in place from small fetches (older page, catch-up after the last
 * seq, a window around an edited message) instead of refetching everything.
 * Pure and dependency-free (node --test).
 */
import type { MessageWire, ProfilesWire } from "@glitch/client/messaging/wire";

export type ChannelHistory = {
  items: MessageWire[];
  profiles: ProfilesWire;
  hasMoreBefore: boolean;
};

export const EMPTY_HISTORY: ChannelHistory = { items: [], profiles: {}, hasMoreBefore: true };

/** Most messages kept per channel in memory and on disk. */
export const MAX_KEPT = 600;

/**
 * Merges `incoming` into `h`: same id replaces (newer version wins), new ids
 * are inserted by seq. Keeps at most MAX_KEPT, dropping the oldest unless
 * `keepOldest` (the user is paging back).
 */
export function mergeHistory(
  h: ChannelHistory,
  incoming: MessageWire[],
  profiles: ProfilesWire | undefined,
  opts: { hasMoreBefore?: boolean; keepOldest?: boolean } = {},
): ChannelHistory {
  if (incoming.length === 0 && !profiles && opts.hasMoreBefore === undefined) return h;
  const byId = new Map<string, MessageWire>();
  for (const m of h.items) byId.set(m.id, m);
  let changed = false;
  for (const m of incoming) {
    const old = byId.get(m.id);
    if (!old || m.version >= old.version) {
      if (old !== m) changed = true;
      byId.set(m.id, m);
    }
  }
  let items = h.items;
  if (changed) {
    items = [...byId.values()].sort((a, b) => a.seq - b.seq);
    if (items.length > MAX_KEPT) items = opts.keepOldest ? items.slice(0, MAX_KEPT) : items.slice(items.length - MAX_KEPT);
  }
  const trimmedOld = changed && !opts.keepOldest && items.length === MAX_KEPT && items[0]?.seq !== h.items[0]?.seq;
  return {
    items,
    profiles: mergeProfiles(h.profiles, profiles),
    hasMoreBefore: trimmedOld ? true : (opts.hasMoreBefore ?? h.hasMoreBefore),
  };
}

/** Same object back when nothing changed (keeps row memoization). */
export function mergeProfiles(cur: ProfilesWire, incoming: ProfilesWire | undefined): ProfilesWire {
  if (!incoming) return cur;
  for (const [id, p] of Object.entries(incoming)) {
    const old = cur[id];
    if (!old || old.displayName !== p.displayName || old.handle !== p.handle || old.avatarSeed !== p.avatarSeed) {
      return { ...cur, ...incoming };
    }
  }
  return cur;
}

export function lastSeq(h: ChannelHistory | undefined): number {
  return h?.items.length ? h.items[h.items.length - 1]!.seq : 0;
}

export function firstSeq(h: ChannelHistory | undefined): number {
  return h?.items.length ? h.items[0]!.seq : 0;
}

/** An optimistic message shown while the send is in flight. */
export function pendingMessage(channelId: string, clientId: string, authorId: string, body: string, afterSeq: number): MessageWire {
  return {
    id: `pending:${clientId}`,
    channel_id: channelId,
    seq: afterSeq + 0.5, // sorts after the last known message, replaced by the real one
    author_id: authorId,
    kind: "USER",
    body,
    format: "PLAIN",
    reply_to: null,
    thread: null,
    attachments: [],
    reactions: [],
    edited_at: null,
    deleted: false,
    pinned: false,
    created_at: new Date().toISOString(),
    version: 0,
  };
}

/** Removes a pending row (the send finished or failed). */
export function dropPending(h: ChannelHistory, clientId: string): ChannelHistory {
  const id = `pending:${clientId}`;
  return h.items.some((m) => m.id === id) ? { ...h, items: h.items.filter((m) => m.id !== id) } : h;
}
