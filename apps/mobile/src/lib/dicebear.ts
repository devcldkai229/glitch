/**
 * DiceBear Critters avatars drawn on the phone, the same way the web draws
 * them (apps/web/src/lib/dicebear.ts): same style, same seed list. The SVG of
 * a seed is computed once and kept (a chat shows the same people often).
 */
import { Avatar, Style } from "@dicebear/core";
import critters from "@dicebear/styles/critters.json";

export const DICEBEAR_STYLE = "critters";

/** Seeds Identity accepts (userprofile.DiceBearSeedAllowlist). */
export const DICEBEAR_SEEDS = [
  "aurora",
  "nexus",
  "orbit",
  "pulse",
  "quartz",
  "signal",
  "vertex",
  "willow",
  "zenith",
  "cascade",
  "ember",
  "flux",
  "glyph",
  "harbor",
  "ivory",
  "jade",
] as const;

const style = new Style(critters as ConstructorParameters<typeof Style>[0]);
const cache = new Map<string, string>();
const MAX = 300;

export function dicebearSvg(seed: string): string {
  let svg = cache.get(seed);
  if (svg) return svg;
  svg = new Avatar(style, { seed, size: 128 }).toString();
  if (cache.size >= MAX) cache.delete(cache.keys().next().value as string);
  cache.set(seed, svg);
  return svg;
}
