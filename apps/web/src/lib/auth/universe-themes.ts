/**
 * "Living Universe" themes for the sign-in pages. Pure data + the seasonal
 * pick (leaf module, node --test). Every picture is an asset the project
 * already ships: Unsplash topic photos (/topics, Unsplash License) and PVFX
 * pixel sprites (/cosmetics/pvfx, CC0).
 */

export const UNIVERSE_THEMES = ["celestial", "sakura", "ocean", "cozy", "cyberpunk", "fantasy"] as const;
export type UniverseTheme = (typeof UNIVERSE_THEMES)[number];

/** Ambient particle kinds, drawn with CSS (see globals.css `.uv-*`). */
export type ParticleKind = "star" | "petal" | "bubble" | "rain" | "mote" | "ember";

export type UniverseSprite = {
  /** PVFX asset key (`pvfx/<family>/<effect>[@variant]`). */
  asset: string;
  /** Centre of the sprite, fractions of the panel. */
  x: number;
  y: number;
  /** Integer pixel scale (crisp pixel art). */
  scale: number;
  /** Parallax depth: 0 (far) .. 1 (near). */
  depth: number;
  /** CSS filter, e.g. turning autumn leaves into petals. */
  filter?: string;
};

export type UniverseCard = {
  /** Topic key: photo `/topics/<key>.webp`, label `topics.labels.<key>`. */
  topic: string;
  x: number;
  y: number;
  rotate: number;
  depth: number;
};

export type UniverseThemeSpec = {
  id: UniverseTheme;
  /** The backdrop artwork and where its subject sits (object-position). */
  photo: string;
  focus: string;
  /** Colour grade of the backdrop (CSS filter). */
  grade: string;
  /** The theme light: tint wash, glows, the swatch ring. */
  tint: string;
  /** A second, deeper light for the horizon. */
  deep: string;
  particles: { kind: ParticleKind; count: number };
  sprites: UniverseSprite[];
  cards: UniverseCard[];
};

export const UNIVERSE: Record<UniverseTheme, UniverseThemeSpec> = {
  celestial: {
    id: "celestial",
    photo: "/topics/tech.cloud-devops.webp",
    focus: "60% 40%",
    grade: "saturate(1.15) brightness(0.72) contrast(1.1)",
    tint: "#8fb4ff",
    deep: "#1b2a6b",
    particles: { kind: "star", count: 46 },
    sprites: [
      { asset: "pvfx/ambient/magic-motes", x: 0.22, y: 0.34, scale: 3, depth: 0.5 },
      { asset: "pvfx/ambient/crystal-glow", x: 0.36, y: 0.6, scale: 2, depth: 0.8 },
    ],
    cards: [
      { topic: "learning.astronomy", x: 0.58, y: 0.16, rotate: 6, depth: 0.7 },
      { topic: "learning.physics", x: 0.76, y: 0.36, rotate: -5, depth: 0.95 },
      { topic: "tech.ai", x: 0.52, y: 0.47, rotate: 3, depth: 0.55 },
    ],
  },
  sakura: {
    id: "sakura",
    photo: "/topics/lifestyle.travel.webp",
    focus: "50% 35%",
    grade: "saturate(1.05) brightness(0.8) hue-rotate(-18deg)",
    tint: "#ffb3cf",
    deep: "#5a1f3f",
    particles: { kind: "petal", count: 26 },
    sprites: [
      { asset: "pvfx/ambient/falling-leaves", x: 0.3, y: 0.24, scale: 3, depth: 0.6, filter: "hue-rotate(300deg) saturate(1.6) brightness(1.25)" },
      { asset: "pvfx/nature/pollen-drift", x: 0.3, y: 0.62, scale: 2, depth: 0.85 },
    ],
    cards: [
      { topic: "design.digital-art", x: 0.58, y: 0.16, rotate: -6, depth: 0.7 },
      { topic: "entertainment.anime", x: 0.76, y: 0.36, rotate: 5, depth: 0.95 },
      { topic: "lifestyle.fashion", x: 0.52, y: 0.47, rotate: -2, depth: 0.55 },
    ],
  },
  ocean: {
    id: "ocean",
    photo: "/topics/building.content.webp",
    focus: "35% 55%",
    grade: "saturate(1.2) brightness(0.72) hue-rotate(150deg)",
    tint: "#7fe3ff",
    deep: "#06324a",
    particles: { kind: "bubble", count: 24 },
    sprites: [
      { asset: "pvfx/ambient/water-sparkle", x: 0.82, y: 0.7, scale: 3, depth: 0.7 },
      { asset: "pvfx/water/bubble-shield", x: 0.26, y: 0.3, scale: 2, depth: 0.9 },
    ],
    cards: [
      { topic: "lifestyle.outdoors", x: 0.58, y: 0.16, rotate: 5, depth: 0.7 },
      { topic: "design.photography", x: 0.76, y: 0.36, rotate: -6, depth: 0.95 },
      { topic: "lifestyle.travel", x: 0.52, y: 0.47, rotate: 2, depth: 0.55 },
    ],
  },
  cozy: {
    id: "cozy",
    photo: "/topics/learning.history.webp",
    focus: "50% 45%",
    grade: "saturate(1.1) brightness(0.68) sepia(0.25)",
    tint: "#ffc98a",
    deep: "#4a2410",
    particles: { kind: "mote", count: 30 },
    sprites: [
      { asset: "pvfx/ambient/candle-flame", x: 0.82, y: 0.68, scale: 4, depth: 0.85 },
      { asset: "pvfx/ambient/lantern-glow", x: 0.28, y: 0.32, scale: 3, depth: 0.6 },
    ],
    cards: [
      { topic: "entertainment.books", x: 0.58, y: 0.16, rotate: -5, depth: 0.7 },
      { topic: "lifestyle.pets", x: 0.76, y: 0.36, rotate: 6, depth: 0.95 },
      { topic: "lifestyle.food", x: 0.52, y: 0.47, rotate: -2, depth: 0.55 },
    ],
  },
  cyberpunk: {
    id: "cyberpunk",
    photo: "/topics/gaming.webp",
    focus: "55% 50%",
    grade: "saturate(1.35) brightness(0.7) contrast(1.15)",
    tint: "#ff5fd2",
    deep: "#2a0a4a",
    particles: { kind: "rain", count: 40 },
    sprites: [
      { asset: "pvfx/scifi/hologram-glitch", x: 0.24, y: 0.3, scale: 3, depth: 0.6 },
      { asset: "pvfx/ambient/broken-wire-sparks", x: 0.34, y: 0.6, scale: 2, depth: 0.9 },
    ],
    cards: [
      { topic: "gaming.pc", x: 0.58, y: 0.16, rotate: 5, depth: 0.7 },
      { topic: "tech.cybersecurity", x: 0.76, y: 0.36, rotate: -6, depth: 0.95 },
      { topic: "entertainment.music", x: 0.52, y: 0.47, rotate: 2, depth: 0.55 },
    ],
  },
  fantasy: {
    id: "fantasy",
    photo: "/topics/gaming.rpg.webp",
    focus: "50% 38%",
    grade: "saturate(1.15) brightness(0.74) hue-rotate(-12deg)",
    tint: "#b9a2ff",
    deep: "#22124a",
    particles: { kind: "ember", count: 28 },
    sprites: [
      { asset: "pvfx/ambient/portal-idle@spirit", x: 0.32, y: 0.56, scale: 3, depth: 0.45 },
      { asset: "pvfx/ambient/fireflies", x: 0.22, y: 0.7, scale: 3, depth: 0.85 },
    ],
    cards: [
      { topic: "gaming.indie", x: 0.58, y: 0.16, rotate: -6, depth: 0.7 },
      { topic: "entertainment.books", x: 0.76, y: 0.36, rotate: 5, depth: 0.95 },
      { topic: "entertainment.movies", x: 0.52, y: 0.47, rotate: -2, depth: 0.55 },
    ],
  },
};

/**
 * The theme of the season (Vietnam's calendar feel): Tết skies, spring
 * blossom, summer sea, a neon August, autumn reading rooms, November's
 * myths, December nights. A launch can pin one with `override`.
 */
export function seasonalTheme(date: Date, override?: string | null): UniverseTheme {
  if (override && isUniverseTheme(override)) return override;
  const m = date.getUTCMonth();
  if (m <= 1 || m === 11) return "celestial";
  if (m <= 3) return "sakura";
  if (m <= 6) return "ocean";
  if (m === 7) return "cyberpunk";
  if (m <= 9) return "cozy";
  return "fantasy";
}

export function isUniverseTheme(v: unknown): v is UniverseTheme {
  return typeof v === "string" && (UNIVERSE_THEMES as readonly string[]).includes(v);
}

/** Deterministic pseudo-random positions for particles (same on server and client). */
export function particleField(count: number, seed: number): { x: number; y: number; size: number; delay: number; duration: number }[] {
  let s = seed >>> 0 || 1;
  const rnd = () => {
    s = (s * 1664525 + 1013904223) >>> 0;
    return s / 4294967296;
  };
  return Array.from({ length: count }, () => ({
    x: rnd(),
    y: rnd(),
    size: rnd(),
    delay: rnd(),
    duration: rnd(),
  }));
}
