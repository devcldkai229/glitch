/**
 * Visual identity helpers for discovery cards: category colour token and
 * topic artwork from a community's real topic keys. Leaf module.
 */

import { ONBOARDING_TOPICS, type TopicCategory } from "../../data/onboarding/topics.ts";
import { topicCategory } from "./shape.ts";

const ART = new Map<string, string>(ONBOARDING_TOPICS.map((t) => [t.key, t.imageSrc]));

export const CATEGORIES: TopicCategory[] = ["technology", "gaming", "design", "entertainment", "learning", "lifestyle", "building"];

/** CSS custom property for a category colour (decorative). */
export function catVar(category: string | null | undefined): string {
  return category && (CATEGORIES as string[]).includes(category) ? `var(--cat-${category})` : "var(--cat-none)";
}

export function primaryCategory(topicKeys: readonly string[]): string | null {
  for (const k of topicKeys) {
    const c = topicCategory(k);
    if (c) return c;
  }
  return null;
}

/** Topic artwork: the first catalog topic with a photo, else null. */
export function topicArt(topicKeys: readonly string[]): string | null {
  for (const k of topicKeys) {
    const a = ART.get(k);
    if (a) return a;
  }
  return null;
}

export function artFor(key: string): string | null {
  return ART.get(key) ?? null;
}

/** Stable 0..n-1 from an id, so two communities sharing a topic photo get different crops. */
export function hashOf(id: string, n: number): number {
  let h = 2166136261;
  for (let i = 0; i < id.length; i++) h = Math.imul(h ^ id.charCodeAt(i), 16777619) >>> 0;
  return h % n;
}

const CROPS = ["50% 50%", "20% 40%", "80% 35%", "50% 15%", "35% 75%", "70% 70%"];
export function cropOf(id: string): string {
  return CROPS[hashOf(id, CROPS.length)];
}

export const TOPIC_CATALOG: string[] = ONBOARDING_TOPICS.map((t) => t.key);

export function topicsByCategory(): Record<string, string[]> {
  const out: Record<string, string[]> = {};
  for (const t of ONBOARDING_TOPICS) (out[t.category] ??= []).push(t.key);
  return out;
}
