/**
 * Local membership collage assets — covers from community fixtures only.
 */

import { COMMUNITY_WORLDS } from "@/data/community/fixtures";

export type MembershipVisualAsset = {
  communityId: string;
  slug: string;
  name: string;
  lettermark: string;
  coverImage: string;
  accent: string;
};

/** Prefer featured / ACTIVE-ish worlds for personal owned-spaces collage. */
export const MEMBERSHIP_COLLAGE_ASSETS: MembershipVisualAsset[] =
  COMMUNITY_WORLDS.filter((w) =>
    [
      "cw-signal-lab",
      "cw-pixel-forge",
      "cw-orbit-ai",
      "cw-type-atelier",
      "cw-night-radio",
      "cw-particle-club",
      "cw-makers-loft",
      "cw-invite-garden",
    ].includes(w.id),
  ).map((w) => ({
    communityId: w.id,
    slug: w.slug,
    name: w.name,
    lettermark: w.lettermark,
    coverImage: w.coverImage,
    accent: w.accent,
  }));

export function assetsForOwnedCount(count: number): MembershipVisualAsset[] {
  const n = Math.max(0, Math.min(count, MEMBERSHIP_COLLAGE_ASSETS.length));
  return MEMBERSHIP_COLLAGE_ASSETS.slice(0, n);
}
