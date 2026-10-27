/**
 * Local cover/icon/attachment paths used by Community fixtures.
 * All files must exist under apps/web/public/topics/.
 */

export const COMMUNITY_ASSET_MANIFEST = [
  "/topics/tech.webp",
  "/topics/tech.programming.webp",
  "/topics/tech.opensource.webp",
  "/topics/tech.ai.webp",
  "/topics/tech.cloud-devops.webp",
  "/topics/tech.gadgets.webp",
  "/topics/gaming.webp",
  "/topics/gaming.indie.webp",
  "/topics/gaming.gamedev.webp",
  "/topics/gaming.pc.webp",
  "/topics/design.uiux.webp",
  "/topics/design.digital-art.webp",
  "/topics/design.graphic.webp",
  "/topics/learning.science.webp",
  "/topics/learning.astronomy.webp",
  "/topics/entertainment.music.webp",
  "/topics/building.products.webp",
  "/topics/building.startups.webp",
] as const;

export type CommunityAssetPath = (typeof COMMUNITY_ASSET_MANIFEST)[number];
