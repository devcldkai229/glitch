/**
 * Friends (Identity) and 1:1 direct messages (Messaging) as the BFF returns
 * them (GL-ADR-031). Type-only leaf module plus pure helpers (node --test).
 */

import { avatarRef } from "../profile/avatar-ref.ts";

export type FriendRelation = "NONE" | "FRIENDS" | "INCOMING" | "OUTGOING" | "SELF";

/** OK | BLOCKING (you blocked them) | DM_CLOSED (friends only) | UNAVAILABLE. */
export type DMReason = "OK" | "BLOCKING" | "DM_CLOSED" | "UNAVAILABLE";

export type FriendUserWire = {
  id: string;
  handle: string;
  display_name: string;
  avatar_kind: string;
  avatar_style?: string | null;
  avatar_seed?: string | null;
  avatar_object_key?: string | null;
};

export type FriendItemWire = {
  id: string;
  user_id: string;
  relation: FriendRelation;
  requested_at: string;
  accepted_at?: string | null;
  updated_at: string;
  user?: FriendUserWire;
};

export type FriendPageWire = { items: FriendItemWire[]; next_cursor?: string };

export type FriendRelationWire = {
  user_id: string;
  relation: FriendRelation;
  friendship_id?: string;
  dm: DMReason;
};

export type FriendSummaryWire = { incoming: number; outgoing: number };

export type RequestOutcome = "REQUESTED" | "ACCEPTED" | "ALREADY_PENDING" | "ALREADY_FRIENDS";

export type DMProfileWire = { displayName: string; handle: string; lettermark?: string; avatarSeed?: string | null };

export type DMWire = {
  id: string;
  peer_user_id: string;
  last_seq: number;
  last_read_seq: number;
  unread: number;
  muted_until?: string;
  last_message?: {
    id: string;
    author_id?: string;
    body?: string;
    sticker_name?: string;
    has_files?: boolean;
    deleted?: boolean;
    at: string;
  };
  created_at: string;
  can_send?: DMReason;
  created?: boolean;
  profiles?: Record<string, DMProfileWire>;
};

export type DMPageWire = { items: DMWire[]; next_cursor?: string; profiles?: Record<string, DMProfileWire> };

/** A friend row as the UI uses it. */
export type Friend = {
  friendshipId: string;
  userId: string;
  relation: FriendRelation;
  displayName: string;
  handle: string;
  avatarSeed: string | null;
  since: string;
};

export function toFriend(w: FriendItemWire): Friend {
  const name = w.user?.display_name || w.user?.handle || "…";
  return {
    friendshipId: w.id,
    userId: w.user_id,
    relation: w.relation,
    displayName: name,
    handle: w.user?.handle ?? w.user_id.slice(0, 8),
    avatarSeed: w.user ? avatarRef(w.user) : null,
    since: w.accepted_at ?? w.requested_at,
  };
}

/** Sort friends: online first, then by name (locale-aware, accent-insensitive). */
export function sortFriends(list: Friend[], online: Record<string, boolean | undefined>, locale: string): Friend[] {
  const coll = new Intl.Collator(locale, { sensitivity: "base" });
  return [...list].sort((a, b) => {
    const oa = online[a.userId] ? 0 : 1;
    const ob = online[b.userId] ? 0 : 1;
    return oa - ob || coll.compare(a.displayName, b.displayName);
  });
}

/** Accent- and case-insensitive match on name or handle ("Phương" ~ "phuong"). */
export function matchesQuery(name: string, handle: string, q: string): boolean {
  const fold = (s: string) => s.normalize("NFD").replace(/\p{M}/gu, "").replace(/đ/g, "d").replace(/Đ/g, "d").toLowerCase();
  const needle = fold(q.trim());
  if (!needle) return true;
  return fold(name).includes(needle) || fold(handle).includes(needle);
}

/** Group consecutive messages of one author within `gapMs` (default 5 min). */
export function startsGroup(
  prev: { authorId: string; createdAt: string } | undefined,
  cur: { authorId: string; createdAt: string },
  gapMs = 5 * 60_000,
): boolean {
  if (!prev || prev.authorId !== cur.authorId) return true;
  return Date.parse(cur.createdAt) - Date.parse(prev.createdAt) > gapMs;
}

/** True when two instants fall on different local calendar days. */
export function newDay(prevIso: string | undefined, curIso: string): boolean {
  if (!prevIso) return true;
  const a = new Date(prevIso);
  const b = new Date(curIso);
  return a.getFullYear() !== b.getFullYear() || a.getMonth() !== b.getMonth() || a.getDate() !== b.getDate();
}

/** Badge text: 1..99, then "99+". */
export function badgeLabel(n: number): string {
  return n > 99 ? "99+" : String(n);
}
