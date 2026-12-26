/**
 * Finding communities (Community discovery, precomputed by its scorer),
 * previews, joining and invites, plus message search (Search, lexical).
 * Community decides who may join; Search only returns messages the caller
 * can read.
 */
import * as Crypto from "expo-crypto";
import { api } from "./api";

export { inviteCode } from "./validate";

const enc = encodeURIComponent;
const C = "/api/gw/community/v1";

export type CommunityCard = {
  id: string;
  slug: string;
  name: string;
  description?: string | null;
  member_count: number;
  topic_keys?: string[] | null;
  join_policy?: string | null;
  icon_v?: string | null;
};
export type CommunityPreview = {
  id: string;
  slug: string;
  name: string;
  description?: string | null;
  visibility: string;
  join_policy: string;
  member_count: number;
  rules?: string[];
  icon_object_key?: string | null;
  categories: { id: string; name: string; channels?: { id: string; name: string; channel_type?: string }[] }[];
};
export type InvitePreview = { community_id: string; name: string; member_count: number; join_policy: string; require_approval: boolean };

/** Icon through the BFF asset route (cached by version). */
export function communityIcon(id: string, v?: string | null): string | null {
  return v ? `/api/community-assets/${id}/icon?v=${encodeURIComponent(v)}` : null;
}

export const discover = {
  communities: (q: { q?: string; sort?: string; offset?: number }) =>
    api<{ items: CommunityCard[] }>("GET", `${C}/discovery/communities`, {
      query: { q: q.q || undefined, sort: q.sort ?? (q.q ? undefined : "trending"), limit: 30, offset: q.offset || undefined },
    }),
  preview: (idOrSlug: string) => api<CommunityPreview>("GET", `${C}/communities/${enc(idOrSlug)}/preview`),
  join: (communityId: string) =>
    api<{ membership_id: string; status: string }>("POST", `${C}/communities/${enc(communityId)}/join`, {
      body: {},
      headers: { "Idempotency-Key": Crypto.randomUUID() },
    }),
  leave: (communityId: string) => api<void>("POST", `${C}/communities/${enc(communityId)}/leave`, { body: {} }),
  invite: (code: string) => api<InvitePreview>("GET", `${C}/invites/${enc(code)}`),
  redeem: (code: string) =>
    api<{ community_id: string; status: string }>("POST", `${C}/invites/${enc(code)}/redeem`, {
      body: {},
      headers: { "Idempotency-Key": Crypto.randomUUID() },
    }),
};

export type Segment = { text: string; hl: boolean };
export type SearchHit = {
  message_id: string;
  channel_id: string;
  seq: number;
  author_id: string | null;
  created_at: string;
  thread_root_id: string | null;
  snippet: Segment[];
};

export const search = {
  messages: (communityId: string, q: string, cursor: string | null) =>
    api<{ items: SearchHit[]; next_cursor: string | null }>("GET", "/api/gw/search/v1/search", {
      query: { q, community_id: communityId, limit: 20, cursor: cursor ?? undefined },
    }),
};
