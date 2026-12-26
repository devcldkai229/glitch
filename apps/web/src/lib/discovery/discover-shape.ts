/**
 * Builds the Discover hub and Topic World payloads (GL-ADR-033) from
 * upstream parts. Pure; failed parts are listed in `degraded`.
 */

import {
  excludeJoined, section, toCard, toDiscussions, toLiveRooms, topicCategory, uniqueCards,
  type CardWire, type DiscussionWire, type OccupancyWire,
} from "./shape.ts";
import type { CommunityCard, DiscoverPayload, LanguageShelf, LiveRoom, TopicPulse, TopicWorldPayload } from "./types.ts";

export type PartLike<T> = { ok: true; data: T } | { ok: false; status: number; code: string };
type Items<T> = PartLike<{ items: T[] }>;

export type PulseWire = {
  topic_key: string; category: string; communities: number; active_communities_24h: number;
  activity_24h: number; activity_7d: number; spark: number[]; top_community_ids?: string[] | null;
};
export type PublicChannelWire = { id: string; community_id: string; name: string; channel_type: string };

const list = <T,>(p: Items<T> | undefined): T[] => (p && p.ok ? p.data.items ?? [] : []);

function cardMap(...parts: (Items<CardWire> | undefined)[]): Map<string, CommunityCard> {
  const m = new Map<string, CommunityCard>();
  for (const p of parts) for (const w of list(p)) if (!m.has(w.id)) m.set(w.id, toCard(w));
  return m;
}

export function toPulse(items: PulseWire[], cards: ReadonlyMap<string, CommunityCard>): TopicPulse[] {
  return items.map((p) => ({
    topicKey: p.topic_key,
    category: p.category || topicCategory(p.topic_key),
    communities: p.communities,
    activeCommunities24h: p.active_communities_24h,
    activity24h: p.activity_24h,
    activity7d: p.activity_7d,
    spark: p.spark?.length === 24 ? p.spark : Array.from({ length: 24 }, (_, i) => p.spark?.[i] ?? 0),
    top: (p.top_community_ids ?? []).map((id) => cards.get(id)).filter((c): c is CommunityCard => Boolean(c)),
  }));
}

export function liveFrom(occ: Items<OccupancyWire> | undefined, cards: ReadonlyMap<string, CommunityCard>, channels: Items<PublicChannelWire> | undefined, joined: ReadonlySet<string>): LiveRoom[] {
  const names = new Map(list(channels).filter((c) => c.channel_type === "VOICE").map((c) => [c.id, c.name]));
  return toLiveRooms(list(occ), cards, names, (id) => joined.has(id));
}

export type DiscoverParts = {
  interests: PartLike<{ topic_keys?: string[] }>;
  joined: ReadonlySet<string>;
  blocked: ReadonlySet<string>;
  featured: Items<CardWire>;
  forYou?: Items<CardWire>;
  live?: Items<OccupancyWire>;
  liveCards?: Items<CardWire>;
  liveChannels?: Items<PublicChannelWire>;
  pulse: Items<PulseWire>;
  pulseCards?: Items<CardWire>[];
  discussions: Items<DiscussionWire>;
  rising: Items<CardWire>;
  gems: Items<CardWire>;
  newest: Items<CardWire>;
  languages: Items<{ language: string; communities: number }>;
  languageShelves?: { language: string; part: Items<CardWire> }[];
  collections: { key: string; part: Items<CardWire> }[];
};

export function buildDiscover(p: DiscoverParts): DiscoverPayload {
  const degraded: string[] = [];
  const note = (name: string, part: PartLike<unknown> | undefined) => {
    if (part && !part.ok && !degraded.includes(name)) degraded.push(name);
  };
  note("interests", p.interests);
  note("featured", p.featured);
  note("forYou", p.forYou);
  note("live", p.live);
  note("live", p.liveCards);
  note("live", p.liveChannels);
  note("pulse", p.pulse);
  note("discussions", p.discussions);
  note("rising", p.rising);
  note("gems", p.gems);
  note("newest", p.newest);
  note("languages", p.languages);
  for (const c of p.collections) note("collections", c.part);

  const interests = p.interests.ok ? p.interests.data.topic_keys ?? [] : [];
  const featuredAll = list(p.featured).map(toCard);
  const featured = excludeJoined(uniqueCards(featuredAll.filter((c) => c.bannerUrl), featuredAll), p.joined, 6);
  const featuredIds = new Set(featured.map((c) => c.id));
  const forYou = excludeJoined(list(p.forYou).map(toCard).filter((c) => !featuredIds.has(c.id)), p.joined, 12);

  const pulseCards = cardMap(...(p.pulseCards ?? []));
  const pulse = toPulse(list(p.pulse), pulseCards);

  const live = liveFrom(p.live, cardMap(p.liveCards), p.liveChannels, p.joined);

  const shelves: LanguageShelf[] = [];
  const langCounts = new Map(list(p.languages).map((l) => [l.language, l.communities]));
  for (const s of p.languageShelves ?? []) {
    const items = list(s.part).map(toCard);
    if (items.length >= 3) shelves.push({ language: s.language, communities: langCounts.get(s.language) ?? items.length, items });
  }

  const collections = p.collections
    .map((c) => ({ key: c.key, items: list(c.part).map(toCard) }))
    .filter((c) => c.items.length >= 3);

  return {
    interests,
    featured: section(featured),
    forYou: section(forYou),
    live: section(live.slice(0, 18)),
    pulse: section(pulse.filter((t) => t.communities > 0)),
    discussions: section(toDiscussions(list(p.discussions), p.blocked).slice(0, 10)),
    rising: section(list(p.rising).map(toCard).slice(0, 12)),
    gems: section(list(p.gems).map(toCard).slice(0, 12)),
    languages: section(shelves),
    collections: section(collections),
    newest: section(list(p.newest).map(toCard).slice(0, 12)),
    joinedIds: [...p.joined],
    degraded,
  };
}

export type TopicParts = {
  topicKey: string;
  joined: ReadonlySet<string>;
  blocked: ReadonlySet<string>;
  pulse: Items<PulseWire>;
  trending: Items<CardWire>;
  rising: Items<CardWire>;
  newest: Items<CardWire>;
  all: Items<CardWire>;
  discussions: Items<DiscussionWire>;
  live?: Items<OccupancyWire>;
  liveChannels?: Items<PublicChannelWire>;
};

export function buildTopic(p: TopicParts): TopicWorldPayload {
  const degraded: string[] = [];
  const note = (name: string, part: PartLike<unknown> | undefined) => {
    if (part && !part.ok && !degraded.includes(name)) degraded.push(name);
  };
  note("pulse", p.pulse);
  note("trending", p.trending);
  note("rising", p.rising);
  note("newest", p.newest);
  note("discussions", p.discussions);
  note("live", p.live);
  note("live", p.liveChannels);

  const cards = cardMap(p.trending, p.rising, p.newest, p.all);
  const pulseAll = toPulse(list(p.pulse), cards);
  const pulse = pulseAll.find((t) => t.topicKey === p.topicKey) ?? null;
  const category = pulse?.category || topicCategory(p.topicKey);
  // Live rooms of this topic's communities only.
  const live = liveFrom(p.live, cards, p.liveChannels, p.joined).filter((r) => r.community.topicKeys.includes(p.topicKey));

  const langs = new Map<string, number>();
  for (const c of list(p.all)) {
    const l = c.primary_language;
    if (l) langs.set(l, (langs.get(l) ?? 0) + 1);
  }
  const related = pulseAll
    .filter((t) => t.topicKey !== p.topicKey && t.topicKey.includes(".") && t.category === category && t.communities > 0)
    .sort((a, b) => b.activity7d - a.activity7d)
    .slice(0, 8)
    .map((t) => t.topicKey);

  return {
    topicKey: p.topicKey,
    category,
    pulse,
    trending: section(list(p.trending).map(toCard).slice(0, 12)),
    rising: section(list(p.rising).map(toCard).slice(0, 8)),
    newest: section(list(p.newest).map(toCard).slice(0, 8)),
    discussions: section(toDiscussions(list(p.discussions), p.blocked).slice(0, 10)),
    live: section(live.slice(0, 12)),
    languages: section([...langs].map(([language, communities]) => ({ language, communities })).sort((a, b) => b.communities - a.communities)),
    related,
    joinedIds: [...p.joined],
    degraded,
  };
}
