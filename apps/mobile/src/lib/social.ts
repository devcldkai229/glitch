/**
 * People: profile cards, friends (Identity through the gateway) and opening a
 * DM (Messaging through the BFF, which adds peer profiles). Identity and
 * Messaging decide what is allowed (blocks, private profiles, DM settings).
 */
import { api } from "./api";
import type { DMWire } from "./bff";

const enc = encodeURIComponent;
const FR = "/api/gw/identity/me/friends";

export type FriendRelation = "NONE" | "FRIENDS" | "INCOMING" | "OUTGOING" | "SELF";
export type DMReason = "OK" | "BLOCKING" | "DM_CLOSED" | "UNAVAILABLE";
export type FriendUser = {
  id: string;
  handle: string;
  display_name: string;
  avatar_kind: string;
  avatar_seed?: string | null;
  avatar_object_key?: string | null;
};
export type FriendItem = { id: string; user_id: string; relation: FriendRelation; requested_at: string; user?: FriendUser };
export type FriendList = "accepted" | "incoming" | "outgoing";
export type RequestOutcome = "REQUESTED" | "ACCEPTED" | "ALREADY_PENDING" | "ALREADY_FRIENDS";

export type ProfileCard = {
  id: string;
  handle: string;
  displayName: string;
  bio: string | null;
  avatarSeed: string | null;
  memberSince: string;
  mutual: { id: string; slug: string; name: string }[];
  restricted: boolean;
};

/** The same avatar reference the web uses (lib/profile/avatar-ref.ts). */
export function avatarRefOf(u: FriendUser): string | null {
  if (u.avatar_kind === "OBJECT") {
    const key = u.avatar_object_key;
    return key ? `/api/avatar/${u.id}?v=${encodeURIComponent(key.slice(key.lastIndexOf("/") + 1))}` : null;
  }
  return u.avatar_kind === "DICEBEAR" ? (u.avatar_seed ?? null) : null;
}

export const social = {
  profile: (handle: string) => api<ProfileCard>("GET", `/api/profile/${enc(handle)}`),
  friends: (status: FriendList) => api<{ items: FriendItem[]; next_cursor?: string }>("GET", FR, { query: { status, limit: 100 } }),
  summary: () => api<{ incoming: number; outgoing: number }>("GET", `${FR}/summary`),
  relation: (userId: string) => api<{ relation: FriendRelation; dm: DMReason }>("GET", `${FR}/${enc(userId)}`),
  request: (userId: string) => api<{ outcome: RequestOutcome }>("POST", FR, { body: { user_id: userId } }),
  requestByHandle: (handle: string) => api<{ outcome: RequestOutcome }>("POST", FR, { body: { handle } }),
  accept: (userId: string) => api<unknown>("POST", `${FR}/${enc(userId)}/accept`),
  remove: (userId: string) => api<void>("DELETE", `${FR}/${enc(userId)}`),
  openDM: (userId: string) => api<DMWire & { can_send?: DMReason }>("POST", "/api/messaging/dms", { body: { user_id: userId } }),
  block: (userId: string) => api<unknown>("POST", "/api/gw/identity/me/blocks", { body: { blocked_user_id: userId } }),
};

export const socialKeys = {
  friends: (s: FriendList) => ["social", "friends", s] as const,
  summary: ["social", "summary"] as const,
  relation: (id: string) => ["social", "relation", id] as const,
  profile: (handle: string) => ["social", "profile", handle] as const,
};
