/**
 * Pure mappers from service wire shapes to the Home & Discover payloads
 * (GL-ADR-033). No I/O: the BFF routes fetch, these functions decide.
 */

import type { CommunityCard, JoinPolicy, LiveRoom, ThreadItem } from "./types.ts";

export type CardWire = {
  id: string;
  slug: string;
  name: string;
  description?: string | null;
  member_count: number;
  topic_keys?: string[] | null;
  primary_language?: string | null;
  join_policy?: string | null;
  created_at: string;
  icon_v?: string | null;
  banner_v?: string | null;
  stats?: { authors_7d?: number | null; messages_7d?: number | null; growth_pct?: number | null } | null;
};

export function assetUrl(id: string, kind: "icon" | "banner", v: string | null | undefined): string | null {
  return v ? `/api/community-assets/${id}/${kind}?v=${encodeURIComponent(v)}` : null;
}

export function toCard(w: CardWire): CommunityCard {
  const jp = w.join_policy === "OPEN" || w.join_policy === "APPROVAL" || w.join_policy === "INVITE_ONLY" ? (w.join_policy as JoinPolicy) : null;
  return {
    id: w.id,
    slug: w.slug,
    name: w.name,
    description: w.description ?? null,
    memberCount: w.member_count,
    topicKeys: w.topic_keys ?? [],
    language: w.primary_language ?? null,
    joinPolicy: jp,
    createdAt: w.created_at,
    iconUrl: assetUrl(w.id, "icon", w.icon_v),
    bannerUrl: assetUrl(w.id, "banner", w.banner_v),
    stats: {
      authors7d: w.stats?.authors_7d ?? null,
      messages7d: w.stats?.messages_7d ?? null,
      growthPct: w.stats?.growth_pct ?? null,
    },
  };
}

/** Drop the communities the viewer already joined, keep order, cap. */
export function excludeJoined(cards: CommunityCard[], joined: ReadonlySet<string>, max: number): CommunityCard[] {
  const out: CommunityCard[] = [];
  for (const c of cards) {
    if (!joined.has(c.id)) out.push(c);
    if (out.length >= max) break;
  }
  return out;
}

/** Unique by id, first occurrence wins. */
export function uniqueCards(...lists: (CommunityCard[] | undefined)[]): CommunityCard[] {
  const seen = new Set<string>();
  const out: CommunityCard[] = [];
  for (const l of lists) {
    for (const c of l ?? []) {
      if (!seen.has(c.id)) {
        seen.add(c.id);
        out.push(c);
      }
    }
  }
  return out;
}

/** A section is shown only with real items. */
export function section<T>(items: T[] | null | undefined, min = 1): T[] | undefined {
  return items && items.length >= min ? items : undefined;
}

export type DiscussionWire = {
  thread_id: string;
  community_id: string;
  channel_id: string;
  name: string;
  reply_count: number;
  last_activity_at: string;
  community_slug: string;
  community_name: string;
  topic_keys?: string[] | null;
  created_by?: string | null;
};

/** Public discussions minus threads started by people the viewer blocked. */
export function toDiscussions(items: DiscussionWire[], blocked: ReadonlySet<string>): ThreadItem[] {
  return items
    .filter((d) => !(d.created_by && blocked.has(d.created_by)))
    .map((d) => ({
      threadId: d.thread_id,
      name: d.name,
      replyCount: d.reply_count,
      lastActivityAt: d.last_activity_at,
      channelId: d.channel_id,
      community: { id: d.community_id, slug: d.community_slug, name: d.community_name, topicKeys: d.topic_keys ?? [] },
    }));
}

export type OccupancyWire = {
  channel_id: string;
  community_id: string;
  participants: number;
  cameras: number;
  screens: number;
  user_limit: number;
  full: boolean;
  active_since: string;
};

/** Live rooms joined with their community card and channel name; rooms without both are dropped. */
export function toLiveRooms(
  occ: OccupancyWire[],
  cards: ReadonlyMap<string, CommunityCard>,
  channelNames: ReadonlyMap<string, string>,
  member: (communityId: string) => boolean,
): LiveRoom[] {
  const out: LiveRoom[] = [];
  for (const o of occ) {
    const community = cards.get(o.community_id);
    const channelName = channelNames.get(o.channel_id);
    if (!community || !channelName || o.participants <= 0) continue;
    out.push({
      channelId: o.channel_id,
      channelName,
      community,
      participants: o.participants,
      cameras: o.cameras,
      screens: o.screens,
      userLimit: o.user_limit,
      full: o.full,
      activeSince: o.active_since,
      member: member(o.community_id),
    });
  }
  return out;
}

/**
 * Intents (Drop In / Radar) map to topic groups only: real data, no guessing
 * about behaviour. Kept in step with services/community domain/discovery.
 */
export const DROP_IN_INTENTS = ["chill", "study", "coding", "gaming", "creative", "language"] as const;
export type DropInIntent = (typeof DROP_IN_INTENTS)[number];

export const RADAR_INTENTS = ["inspiration", "learn", "teammates", "chill", "creative"] as const;
export type RadarIntent = (typeof RADAR_INTENTS)[number];

const INTENT_RULES: Record<string, { categories?: string[]; topics?: string[]; language?: string }> = {
  chill: { categories: ["lifestyle", "entertainment"] },
  study: { categories: ["learning"] },
  coding: { topics: ["tech.programming", "tech.cloud-devops", "tech.opensource", "gaming.gamedev", "tech.ai"] },
  gaming: { categories: ["gaming"] },
  creative: { categories: ["design"] },
  language: { topics: ["learning.languages"], language: "mul" },
};

export function topicCategory(key: string): string {
  const head = key.split(".")[0];
  if (head === "tech") return "technology";
  return ["gaming", "design", "entertainment", "learning", "lifestyle", "building"].includes(head) ? head : "";
}

export function matchesIntent(intent: string, topicKeys: string[], language: string | null): boolean {
  const r = INTENT_RULES[intent];
  if (!r) return false;
  if (r.language && language === r.language) return true;
  return topicKeys.some((k) => (r.topics ?? []).includes(k) || (r.categories ?? []).includes(topicCategory(k)));
}

/** Collections: rule-based, shown only with at least 3 real communities. */
export const COLLECTION_RULES: { key: string; topic?: string; language?: string; sort: string }[] = [
  { key: "vnBuilders", topic: "building.startups,building.entrepreneurship,building.products,building.marketing,building.finance,building.content,tech.programming", language: "vi", sort: "trending" },
  { key: "learnTogether", topic: "learning.science,learning.astronomy,learning.mathematics,learning.physics,learning.history,learning.languages,learning.education", sort: "trending" },
  { key: "creativeStudio", topic: "design.uiux,design.graphic,design.digital-art,design.photography,design.3d,design.animation,design.architecture", sort: "trending" },
  { key: "gameNight", topic: "gaming,gaming.pc,gaming.console,gaming.indie,gaming.esports,gaming.gamedev,gaming.rpg", sort: "members" },
  { key: "globalEnglish", language: "en", sort: "trending" },
];

/** Main languages a community may declare (kept in step with services/community domain/community/language.go). */
export const PRIMARY_LANGUAGES = ["vi", "en", "ja", "ko", "zh", "th", "es", "fr", "de", "pt", "id", "ms", "ru", "hi", "mul"] as const;
