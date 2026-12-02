/**
 * Live Discovery (GL-ADR-044): categories on the GLITCH topic taxonomy, a
 * baseline ranking and the sections of the Discover page. Pure (node --test).
 * The ranking is a transparent baseline (viewers, the viewer's interests,
 * who they follow, freshness); `rank` is the one seam a learned recommender
 * replaces later, with the same inputs and output.
 */

export type DiscoverLive = {
  id: string;
  host_user_id: string;
  origin_type: "PERSONAL" | "COMMUNITY" | "CHANNEL";
  community_id: string | null;
  title: string;
  orientation: "LANDSCAPE" | "PORTRAIT";
  topic_key?: string | null;
  viewers: number;
  live_at: string | null;
  thumbnail_at?: string | null;
};

export type DiscoverContext = {
  /** The viewer's interest topic keys (Identity). */
  interests: readonly string[];
  /** Users the viewer follows (accepted). */
  following: ReadonlySet<string>;
  now: number;
};

export type CategoryId =
  | "for-you"
  | "following"
  | "gaming"
  | "chatting"
  | "music"
  | "creative"
  | "anime"
  | "tech"
  | "learning"
  | "lifestyle"
  | "building"
  | "community";

type Category = { id: CategoryId; match: (b: DiscoverLive, c: DiscoverContext) => boolean };

const prefix = (p: string) => (b: DiscoverLive) => Boolean(b.topic_key && (b.topic_key === p || b.topic_key.startsWith(`${p}.`)));
const oneOf = (keys: string[]) => (b: DiscoverLive) => Boolean(b.topic_key && keys.includes(b.topic_key));

/** Category bar order. "For you" and "Following" are personal; the rest are the taxonomy. */
export const LIVE_CATEGORIES: readonly Category[] = [
  { id: "for-you", match: () => true },
  { id: "following", match: (b, c) => c.following.has(b.host_user_id) },
  { id: "gaming", match: prefix("gaming") },
  { id: "chatting", match: (b) => !b.topic_key || b.topic_key === "entertainment.podcasts" },
  { id: "music", match: oneOf(["entertainment.music", "entertainment.kpop"]) },
  { id: "creative", match: prefix("design") },
  { id: "anime", match: oneOf(["entertainment.anime"]) },
  { id: "tech", match: (b) => prefix("tech")(b) || prefix("building")(b) },
  { id: "learning", match: prefix("learning") },
  { id: "lifestyle", match: prefix("lifestyle") },
  { id: "building", match: prefix("building") },
  { id: "community", match: (b) => b.origin_type !== "PERSONAL" },
];

/** Gaming can be explored game type by game type (taxonomy topics). */
export const GAMING_TOPICS = ["gaming.pc", "gaming.console", "gaming.indie", "gaming.esports", "gaming.rpg", "gaming.gamedev"] as const;

export function inCategory(b: DiscoverLive, id: CategoryId, c: DiscoverContext): boolean {
  return LIVE_CATEGORIES.find((x) => x.id === id)?.match(b, c) ?? false;
}

/** The category of a topic key (its taxonomy root), or null. */
export function topicRoot(topic: string | null | undefined): string | null {
  if (!topic) return null;
  return topic.split(".")[0] ?? null;
}

/** Baseline score: popular, close to the viewer's interests, from people they follow, fresh. */
export function score(b: DiscoverLive, c: DiscoverContext): number {
  let s = 2 * Math.log1p(Math.max(0, b.viewers));
  if (b.topic_key) {
    if (c.interests.includes(b.topic_key)) s += 3;
    else if (c.interests.some((i) => topicRoot(i) === topicRoot(b.topic_key))) s += 1.5;
  }
  if (c.following.has(b.host_user_id)) s += 4;
  const live = b.live_at ? Date.parse(b.live_at) : NaN;
  if (Number.isFinite(live) && c.now - live < 15 * 60_000) s += 1;
  return s;
}

/** The ranking seam: highest score first, ties by viewers then id (stable). */
export function rank<T extends DiscoverLive>(items: readonly T[], c: DiscoverContext): T[] {
  return [...items]
    .map((b) => ({ b, s: score(b, c) }))
    .sort((x, y) => y.s - x.s || y.b.viewers - x.b.viewers || (x.b.id < y.b.id ? -1 : 1))
    .map((x) => x.b);
}

export type SectionId =
  | "trending"
  | "for-you"
  | "following"
  | "gaming"
  | "music"
  | "creative"
  | "learning-tech"
  | "community"
  | "rising";

export type Section<T> = { id: SectionId; items: T[]; layout: "editorial" | "shelf" | "grid" | "portrait" };

/**
 * The Discover page below the featured hero. Each section keeps its own
 * layout so the page reads as an editorial page, not a wall of equal cards.
 * Empty sections are left out (no filler).
 */
export function sections<T extends DiscoverLive>(items: readonly T[], c: DiscoverContext): Section<T>[] {
  const ranked = rank(items, c);
  const byViewers = [...items].sort((a, b) => b.viewers - a.viewers || (a.id < b.id ? -1 : 1));
  const median = byViewers.length ? byViewers[Math.floor(byViewers.length / 2)].viewers : 0;
  const recent = [...items].sort((a, b) => Date.parse(b.live_at ?? "0") - Date.parse(a.live_at ?? "0"));
  const pick = (f: (b: T) => boolean) => ranked.filter(f);
  const out: Section<T>[] = [
    { id: "trending", items: byViewers.slice(0, 8), layout: "editorial" },
    { id: "for-you", items: ranked.slice(0, 12), layout: "shelf" },
    { id: "following", items: pick((b) => c.following.has(b.host_user_id)), layout: "shelf" },
    { id: "gaming", items: pick((b) => inCategory(b, "gaming", c)), layout: "grid" },
    { id: "music", items: pick((b) => inCategory(b, "music", c) || inCategory(b, "chatting", c)), layout: "portrait" },
    { id: "creative", items: pick((b) => inCategory(b, "creative", c) || inCategory(b, "anime", c)), layout: "shelf" },
    { id: "learning-tech", items: pick((b) => inCategory(b, "learning", c) || inCategory(b, "tech", c)), layout: "grid" },
    { id: "community", items: pick((b) => b.origin_type !== "PERSONAL"), layout: "shelf" },
    { id: "rising", items: recent.filter((b) => b.viewers <= median).slice(0, 12), layout: "shelf" },
  ];
  return out.filter((s) => s.items.length > 0);
}

/** Featured hero: the best few, landscape and portrait alike. */
export function featured<T extends DiscoverLive>(items: readonly T[], c: DiscoverContext, n = 5): T[] {
  return rank(items, c).slice(0, n);
}

/** How long a broadcast has been live: "12:05" or "1:02:03". */
export function liveFor(liveAt: string | null | undefined, now: number): string {
  const t = liveAt ? Date.parse(liveAt) : NaN;
  if (!Number.isFinite(t)) return "";
  const s = Math.max(0, Math.floor((now - t) / 1000));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  const two = (n: number) => String(n).padStart(2, "0");
  return h > 0 ? `${h}:${two(m)}:${two(sec)}` : `${m}:${two(sec)}`;
}

/** Artwork of a topic for cards without a thumbnail yet (shipped Unsplash topic photos). */
const ROOT_ART: Record<string, string> = {
  gaming: "gaming",
  tech: "tech",
  design: "design.digital-art",
  entertainment: "entertainment.music",
  learning: "learning.science",
  lifestyle: "lifestyle.travel",
  building: "building.startups",
};
const TOPIC_ART = /^(tech|gaming|design|entertainment|learning|lifestyle|building)\.[a-z-]+$/;

export function topicArt(topic: string | null | undefined): string {
  if (topic && TOPIC_ART.test(topic)) return `/topics/${topic}.webp`;
  const root = topicRoot(topic);
  return `/topics/${(root && ROOT_ART[root]) || "entertainment.podcasts"}.webp`;
}
