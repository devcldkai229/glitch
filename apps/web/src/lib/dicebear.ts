import { Avatar, Style } from "@dicebear/core";
import critters from "@dicebear/styles/critters.json" with { type: "json" };

/** DiceBear Critters — original palette and built-in backgrounds. */
export const DICEBEAR_STYLE = "critters";

const crittersStyle = new Style(critters);

/** Curated seeds for the onboarding picker. */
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

export function dicebearPreviewUrl(seed: string): string {
  // No backgroundColor override — keep Critters' default colors and background.
  // See https://www.dicebear.com/styles/critters/
  const avatar = new Avatar(crittersStyle, {
    seed,
    size: 128,
  });
  return avatar.toDataUri();
}

export function defaultDicebearAvatar() {
  const seed = DICEBEAR_SEEDS[0];
  return {
    type: "dicebear" as const,
    style: DICEBEAR_STYLE,
    seed,
    previewUrl: dicebearPreviewUrl(seed),
  };
}
