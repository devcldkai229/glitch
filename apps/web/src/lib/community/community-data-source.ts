/**
 * fixture (default) = CE fixtures / zustand rehearsal.
 * live = BFF → Community (+ Identity ResolveBatch).
 *
 * Prefer NEXT_PUBLIC_ so client components can branch without a second round-trip.
 */

export type CommunityDataSource = "fixture" | "live";

export function getCommunityDataSource(): CommunityDataSource {
  const raw = (
    process.env.NEXT_PUBLIC_COMMUNITY_DATA_SOURCE ??
    process.env.COMMUNITY_DATA_SOURCE ??
    "fixture"
  )
    .trim()
    .toLowerCase();
  return raw === "live" ? "live" : "fixture";
}

export function isCommunityLive(): boolean {
  return getCommunityDataSource() === "live";
}
