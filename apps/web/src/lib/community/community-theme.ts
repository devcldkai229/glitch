/**
 * A community's visual identity, derived from its real topic keys
 * (Community settings.topic_keys, primary first). Never invented: a community
 * without topics gets a name-hashed accent and no artwork.
 *
 * Relative .ts import (not "@/") so `node --test` can run the unit test.
 */
import { ONBOARDING_TOPICS, type TopicCategory } from "../../data/onboarding/topics.ts";

export type CommunityTheme = {
  /** Valid catalog keys, primary first (unknown keys dropped). */
  topicKeys: string[];
  category: TopicCategory | null;
  /** /topics/<key>.webp of the primary topic, or null. */
  artwork: string | null;
  /** Key into lib/home/community-accent.ts. */
  accent: CommunityAccent;
};

export type CommunityAccent = "workshop" | "arcade" | "lab" | "design" | "open" | "indie" | "applied";

/** One accent family per topic category, so gaming / music / tech spaces read differently at a glance. */
export const CATEGORY_ACCENT: Record<TopicCategory, CommunityAccent> = {
  technology: "workshop",
  gaming: "arcade",
  design: "design",
  entertainment: "indie",
  learning: "lab",
  lifestyle: "open",
  building: "applied",
};

const ACCENTS: CommunityAccent[] = ["workshop", "arcade", "lab", "design", "open", "indie", "applied"];

const TOPICS = new Map<string, { category: TopicCategory; imageSrc: string }>(
  ONBOARDING_TOPICS.map((t) => [t.key, { category: t.category, imageSrc: t.imageSrc }]),
);

function hashAccent(seed: string): CommunityAccent {
  let h = 0;
  for (let i = 0; i < seed.length; i++) h = (h * 31 + seed.charCodeAt(i)) >>> 0;
  return ACCENTS[h % ACCENTS.length];
}

export function communityTheme(topicKeys: readonly string[] | null | undefined, name: string): CommunityTheme {
  const keys = (topicKeys ?? []).filter((k) => TOPICS.has(k));
  const primary = keys[0] ? TOPICS.get(keys[0]) : undefined;
  return {
    topicKeys: keys,
    category: primary?.category ?? null,
    artwork: primary?.imageSrc ?? null,
    accent: primary ? CATEGORY_ACCENT[primary.category] : hashAccent(name),
  };
}
