/**
 * Browser calls for friends (Identity, through the generic gateway) and the
 * DM inbox (Messaging BFF, which adds peer profiles). Same-origin cookie
 * session only; the BFF attaches the access token.
 */

import { bffFetch } from "@/lib/bff/client";
import { messagingCall } from "@/lib/messaging/live-client";
import type {
  DMPageWire,
  DMWire,
  FriendItemWire,
  FriendPageWire,
  FriendRelationWire,
  FriendSummaryWire,
  RequestOutcome,
} from "@/lib/social/types";

const ID = "/api/gw/identity/me/friends";
const enc = encodeURIComponent;

export type FriendList = "accepted" | "incoming" | "outgoing";

export const socialApi = {
  friends: (status: FriendList, cursor?: string) =>
    bffFetch<FriendPageWire>(`${ID}?status=${status}&limit=100${cursor ? `&cursor=${enc(cursor)}` : ""}`),
  summary: () => bffFetch<FriendSummaryWire>(`${ID}/summary`),
  relation: (userId: string) => bffFetch<FriendRelationWire>(`${ID}/${enc(userId)}`),
  request: (userId: string) =>
    bffFetch<{ outcome: RequestOutcome; friendship: FriendItemWire }>(ID, { method: "POST", body: { user_id: userId } }),
  /** By exact username: works for private profiles too and returns no profile. */
  requestByHandle: (handle: string) =>
    bffFetch<{ outcome: RequestOutcome; friendship: FriendItemWire }>(ID, { method: "POST", body: { handle } }),
  accept: (userId: string) => bffFetch<{ friendship: FriendItemWire }>(`${ID}/${enc(userId)}/accept`, { method: "POST" }),
  remove: (userId: string) => bffFetch<void>(`${ID}/${enc(userId)}`, { method: "DELETE" }),
  /** Resolve "@handle" to a user id (Identity applies profile visibility). */
  byHandle: (handle: string) =>
    bffFetch<{ id: string; handle: string; display_name: string }>(`/api/gw/identity/users/by-handle/${enc(handle)}`),

  dms: (cursor?: string) => messagingCall<DMPageWire>("GET", "dms", { query: { cursor, limit: 30 } }),
  dm: (id: string) => messagingCall<DMWire>("GET", `dms/${enc(id)}`),
  openDM: (userId: string) => messagingCall<DMWire>("POST", "dms", { body: { user_id: userId } }),
  hideDM: (id: string) => messagingCall<void>("DELETE", `dms/${enc(id)}`),
  /** Announce typing in a DM (best effort; the server throttles to one per 2s). */
  typing: (channelId: string) => messagingCall<void>("POST", `channels/${enc(channelId)}/typing`),
  dmUnread: () => messagingCall<{ conversations: number }>("GET", "dms/unread"),
};

/** TanStack keys (root "social"); DM history reuses messagingQueryKeys.history. */
export const socialKeys = {
  all: ["social"] as const,
  friends: (status: FriendList) => ["social", "friends", status] as const,
  summary: ["social", "friends-summary"] as const,
  relation: (userId: string) => ["social", "relation", userId] as const,
  dms: ["social", "dms"] as const,
  dm: (id: string) => ["social", "dm", id] as const,
  dmUnread: ["social", "dm-unread"] as const,
};
