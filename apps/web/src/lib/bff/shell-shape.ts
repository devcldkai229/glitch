/**
 * Shapes the app-shell aggregate (GET /api/bff/shell) from its upstream
 * parts. Pure and dependency-free so node --test covers the partial-failure
 * rules: a failed part becomes null plus an entry in `errors`, never a 500.
 */

import { avatarRef } from "../profile/avatar-ref.ts";

export type PartLike<T> = { ok: true; data: T } | { ok: false; status: number; code: string };

export type ShellCommunity = {
  id: string;
  slug: string;
  name: string;
  memberCount: number;
  iconObjectKey: string | null;
  /** Unread mentions/replies in this community (Notification #3). */
  mentions: number;
  /** channelId → unread mentions/replies. */
  channelMentions: Record<string, number>;
};

export type ShellMe = {
  id: string;
  handle: string;
  displayName: string;
  status: string;
  avatarKind: string;
  avatarStyle: string | null;
  avatarSeed: string | null;
  avatarObjectKey: string | null;
  onboardingCompleted: boolean;
};

export type ShellPlan = {
  code: string;
  name: string;
  status: string | null;
  tierRank: number;
};

export type ShellDto = {
  me: ShellMe | null;
  communities: ShellCommunity[] | null;
  notifications: { unread: number; capped: boolean } | null;
  plan: ShellPlan | null;
  /** Parts that failed, e.g. { notifications: "unavailable" }; the UI degrades per part. */
  errors: Record<string, string>;
};

type AnyRec = Record<string, unknown>;
const rec = (v: unknown): AnyRec => (v && typeof v === "object" ? (v as AnyRec) : {});
const s = (v: unknown): string => (typeof v === "string" ? v : "");
const sn = (v: unknown): string | null => (typeof v === "string" && v ? v : null);
const n = (v: unknown): number => (typeof v === "number" && Number.isFinite(v) ? v : 0);

export function shapeMe(raw: unknown): ShellMe {
  const r = rec(raw);
  return {
    id: s(r.id), handle: s(r.handle), displayName: s(r.display_name) || s(r.handle), status: s(r.status),
    avatarKind: s(r.avatar_kind), avatarStyle: sn(r.avatar_style), // A seed or the uploaded image (avatar-ref.ts): rail, voice and shop all show it.
    avatarSeed: avatarRef({ id: s(r.id), avatar_kind: s(r.avatar_kind), avatar_seed: sn(r.avatar_seed), avatar_object_key: sn(r.avatar_object_key) }),
    avatarObjectKey: sn(r.avatar_object_key), onboardingCompleted: Boolean(r.onboarding_completed_at),
  };
}

/** Joins my communities with Notification badges (communities without badges get 0). */
export function shapeCommunities(rawList: unknown, rawBadges: unknown | null): ShellCommunity[] {
  const items = Array.isArray(rec(rawList).items) ? (rec(rawList).items as unknown[]) : [];
  const badges = new Map<string, { count: number; channels: Record<string, number> }>();
  const comms = Array.isArray(rec(rawBadges).communities) ? (rec(rawBadges).communities as unknown[]) : [];
  for (const c of comms) {
    const cr = rec(c);
    const id = s(cr.community_id);
    if (!id) continue;
    const channels: Record<string, number> = {};
    for (const ch of Array.isArray(cr.channels) ? (cr.channels as unknown[]) : []) {
      const chr = rec(ch);
      if (s(chr.channel_id)) channels[s(chr.channel_id)] = n(chr.count);
    }
    badges.set(id, { count: n(cr.count), channels });
  }
  return items.map((it) => {
    const r = rec(it);
    const b = badges.get(s(r.id));
    return {
      id: s(r.id), slug: s(r.slug), name: s(r.name), memberCount: n(r.member_count),
      iconObjectKey: sn(r.icon_object_key), mentions: b?.count ?? 0, channelMentions: b?.channels ?? {},
    };
  });
}

/** The current plan from Subscription #2 (`GET /v1/me/billing`); FREE when none. */
export function shapePlan(raw: unknown): ShellPlan {
  const r = rec(raw);
  const plan = rec(r.plan);
  const sub = rec(r.subscription);
  return {
    code: s(plan.code) || "FREE",
    name: s(plan.name) || "Free",
    status: sn(sub.status),
    tierRank: n(plan.tier_rank),
  };
}

export function buildShell(parts: {
  me: PartLike<unknown>;
  communities: PartLike<unknown>;
  unread: PartLike<unknown>;
  badges: PartLike<unknown>;
  billing: PartLike<unknown>;
}): ShellDto {
  const errors: Record<string, string> = {};
  const fail = (key: string, p: PartLike<unknown>) => {
    if (!p.ok) errors[key] = p.code;
    return null;
  };
  const me = parts.me.ok ? shapeMe(parts.me.data) : fail("me", parts.me);
  if (!parts.badges.ok) errors.badges = parts.badges.code;
  const communities = parts.communities.ok
    ? shapeCommunities(parts.communities.data, parts.badges.ok ? parts.badges.data : null)
    : fail("communities", parts.communities);
  const unread = parts.unread.ok
    ? { unread: n(rec(parts.unread.data).count), capped: Boolean(rec(parts.unread.data).capped) }
    : fail("notifications", parts.unread);
  const plan = parts.billing.ok ? shapePlan(parts.billing.data) : fail("plan", parts.billing);
  return { me, communities, notifications: unread, plan, errors };
}
