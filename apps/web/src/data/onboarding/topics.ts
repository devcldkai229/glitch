/**
 * Frontend-only onboarding topic catalog (preview UI).
 * Not wired to Identity Service taxonomy — reconcile later.
 *
 * Image sources: Unsplash License (https://unsplash.com/license).
 * Local files under /onboarding/topics/{key}.webp
 */

export type TopicCategory =
  | "technology"
  | "gaming"
  | "design"
  | "entertainment"
  | "learning"
  | "lifestyle"
  | "building";

export type OnboardingTopic = {
  key: string;
  label: string;
  category: TopicCategory;
  imageSrc: string;
  alt: string;
  /** Unsplash photo page for attribution */
  unsplashId: string;
};

export const ONBOARDING_TOPICS = [
  // Core (preserved)
  {
    key: "tech",
    label: "Technology",
    category: "technology",
    imageSrc: "/onboarding/topics/tech.webp",
    alt: "Close-up of computer hardware and circuit boards on a dark desk",
    unsplashId: "1518770660439-4636190af475",
  },
  {
    key: "gaming",
    label: "Gaming",
    category: "gaming",
    imageSrc: "/onboarding/topics/gaming.webp",
    alt: "Atmospheric gaming setup with monitor glow in a dark room",
    unsplashId: "1542751371-adc38448a05e",
  },
  {
    key: "tech.ai",
    label: "Artificial Intelligence",
    category: "technology",
    imageSrc: "/onboarding/topics/tech.ai.webp",
    alt: "Abstract luminous network suggesting machine intelligence",
    unsplashId: "1677442136019-21780ecad995",
  },
  // Technology & Engineering
  {
    key: "tech.programming",
    label: "Programming",
    category: "technology",
    imageSrc: "/onboarding/topics/tech.programming.webp",
    alt: "Developer workspace with code on a laptop screen",
    unsplashId: "1461749280684-dccba630e2f6",
  },
  {
    key: "tech.cybersecurity",
    label: "Cybersecurity",
    category: "technology",
    imageSrc: "/onboarding/topics/tech.cybersecurity.webp",
    alt: "Digital lock and cybersecurity motif on a dark display",
    unsplashId: "1550751827-4bd374c3f58b",
  },
  {
    key: "tech.robotics",
    label: "Robotics",
    category: "technology",
    imageSrc: "/onboarding/topics/tech.robotics.webp",
    alt: "Industrial robot arm in a modern factory",
    unsplashId: "1485827404703-89b55fcc595e",
  },
  {
    key: "tech.cloud-devops",
    label: "Cloud & DevOps",
    category: "technology",
    imageSrc: "/onboarding/topics/tech.cloud-devops.webp",
    alt: "Server racks illuminated in a data center aisle",
    unsplashId: "1451187580459-43490279c0fa",
  },
  {
    key: "tech.opensource",
    label: "Open Source",
    category: "technology",
    imageSrc: "/onboarding/topics/tech.opensource.webp",
    alt: "Collaborative coding session with multiple laptops",
    unsplashId: "1522071820081-009f0129c71c",
  },
  {
    key: "tech.gadgets",
    label: "Gadgets",
    category: "technology",
    imageSrc: "/onboarding/topics/tech.gadgets.webp",
    alt: "Modern consumer gadgets arranged on a clean surface",
    unsplashId: "1511707171634-5f897ff02aa9",
  },
  // Gaming
  {
    key: "gaming.pc",
    label: "PC Gaming",
    category: "gaming",
    imageSrc: "/onboarding/topics/gaming.pc.webp",
    alt: "RGB-lit PC gaming desktop and keyboard",
    unsplashId: "1593305841991-05c297ba4575",
  },
  {
    key: "gaming.console",
    label: "Console Gaming",
    category: "gaming",
    imageSrc: "/onboarding/topics/gaming.console.webp",
    alt: "Game controller resting in soft ambient light",
    unsplashId: "1606144042614-b2417e99c4e3",
  },
  {
    key: "gaming.indie",
    label: "Indie Games",
    category: "gaming",
    imageSrc: "/onboarding/topics/gaming.indie.webp",
    alt: "Pixel-art inspired colorful creative game mood",
    unsplashId: "1493711662062-fa541adb3fc8",
  },
  {
    key: "gaming.esports",
    label: "Esports",
    category: "gaming",
    imageSrc: "/onboarding/topics/gaming.esports.webp",
    alt: "Esports arena stage with dramatic lighting",
    unsplashId: "1542751110-97427bbecf20",
  },
  {
    key: "gaming.gamedev",
    label: "Game Development",
    category: "gaming",
    imageSrc: "/onboarding/topics/gaming.gamedev.webp",
    alt: "Game design sketches and tablet on a creative desk",
    unsplashId: "1552820728-8b83bb6b773f",
  },
  {
    key: "gaming.rpg",
    label: "RPG & Fantasy",
    category: "gaming",
    imageSrc: "/onboarding/topics/gaming.rpg.webp",
    alt: "Fantasy landscape with misty mountains and dramatic sky",
    unsplashId: "1518709268805-4e9042af9f23",
  },
  // Design & Creativity
  {
    key: "design.uiux",
    label: "UI/UX Design",
    category: "design",
    imageSrc: "/onboarding/topics/design.uiux.webp",
    alt: "UI wireframes and design tools on a desk",
    unsplashId: "1561070791-2526d30994b5",
  },
  {
    key: "design.graphic",
    label: "Graphic Design",
    category: "design",
    imageSrc: "/onboarding/topics/design.graphic.webp",
    alt: "Bold graphic design materials and color swatches",
    unsplashId: "1558655146-d09347e92766",
  },
  {
    key: "design.digital-art",
    label: "Digital Art",
    category: "design",
    imageSrc: "/onboarding/topics/design.digital-art.webp",
    alt: "Digital illustration tablet with stylus",
    unsplashId: "1618005182384-a83a8bd57fbe",
  },
  {
    key: "design.photography",
    label: "Photography",
    category: "design",
    imageSrc: "/onboarding/topics/design.photography.webp",
    alt: "Vintage camera and photographic composition",
    unsplashId: "1516035069371-29a1b244cc32",
  },
  {
    key: "design.3d",
    label: "3D Art",
    category: "design",
    imageSrc: "/onboarding/topics/design.3d.webp",
    alt: "Abstract 3D rendered geometric forms",
    unsplashId: "1633356122544-f134324a6cee",
  },
  {
    key: "design.animation",
    label: "Animation",
    category: "design",
    imageSrc: "/onboarding/topics/design.animation.webp",
    alt: "Motion design frames and creative studio lighting",
    unsplashId: "1574717024653-61fd2cf4d44d",
  },
  {
    key: "design.architecture",
    label: "Architecture",
    category: "design",
    imageSrc: "/onboarding/topics/design.architecture.webp",
    alt: "Striking modern architectural facade",
    unsplashId: "1487958449943-2429e8be8625",
  },
  // Music & Entertainment
  {
    key: "entertainment.music",
    label: "Music",
    category: "entertainment",
    imageSrc: "/onboarding/topics/entertainment.music.webp",
    alt: "Concert stage lights and atmospheric music performance",
    unsplashId: "1470225620780-dba8ba36b745",
  },
  {
    key: "entertainment.movies",
    label: "Movies",
    category: "entertainment",
    imageSrc: "/onboarding/topics/entertainment.movies.webp",
    alt: "Cinema seats facing a glowing movie screen",
    unsplashId: "1478720568477-152d9b164e26",
  },
  {
    key: "entertainment.anime",
    label: "Anime & Manga",
    category: "entertainment",
    imageSrc: "/onboarding/topics/entertainment.anime.webp",
    alt: "Colorful illustrated art books and manga aesthetic",
    unsplashId: "1613376023733-0a73315d9b06",
  },
  {
    key: "entertainment.tv",
    label: "TV Series",
    category: "entertainment",
    imageSrc: "/onboarding/topics/entertainment.tv.webp",
    alt: "Living room TV glow for evening series watching",
    unsplashId: "1522869635100-9f4c5e86aa37",
  },
  {
    key: "entertainment.kpop",
    label: "K-Pop",
    category: "entertainment",
    imageSrc: "/onboarding/topics/entertainment.kpop.webp",
    alt: "Vibrant stage performance lights and crowd energy",
    unsplashId: "1501281668745-f7f57925c3b4",
  },
  {
    key: "entertainment.books",
    label: "Books & Literature",
    category: "entertainment",
    imageSrc: "/onboarding/topics/entertainment.books.webp",
    alt: "Stack of books with warm reading light",
    unsplashId: "1512820790803-83ca734da794",
  },
  {
    key: "entertainment.podcasts",
    label: "Podcasts",
    category: "entertainment",
    imageSrc: "/onboarding/topics/entertainment.podcasts.webp",
    alt: "Studio microphone ready for a podcast recording",
    unsplashId: "1478737270239-2f02b77fc618",
  },
  // Science & Learning
  {
    key: "learning.science",
    label: "Science",
    category: "learning",
    imageSrc: "/onboarding/topics/learning.science.webp",
    alt: "Laboratory glassware and scientific experiment",
    unsplashId: "1532094349884-543bc11b234d",
  },
  {
    key: "learning.astronomy",
    label: "Space & Astronomy",
    category: "learning",
    imageSrc: "/onboarding/topics/learning.astronomy.webp",
    alt: "Deep-space nebula and stars across the night sky",
    unsplashId: "1446776653964-20c1d3a81b06",
  },
  {
    key: "learning.mathematics",
    label: "Mathematics",
    category: "learning",
    imageSrc: "/onboarding/topics/learning.mathematics.webp",
    alt: "Chalkboard covered in mathematical equations",
    unsplashId: "1635070041078-e363dbe005cb",
  },
  {
    key: "learning.physics",
    label: "Physics",
    category: "learning",
    imageSrc: "/onboarding/topics/learning.physics.webp",
    alt: "Particle trails and abstract physics visualization",
    unsplashId: "1581091226825-a6a2a5aee158",
  },
  {
    key: "learning.history",
    label: "History",
    category: "learning",
    imageSrc: "/onboarding/topics/learning.history.webp",
    alt: "Ancient stone architecture and historical ruins",
    unsplashId: "1568667256549-094345857637",
  },
  {
    key: "learning.languages",
    label: "Languages",
    category: "learning",
    imageSrc: "/onboarding/topics/learning.languages.webp",
    alt: "Open language textbooks and handwritten notes",
    unsplashId: "1546410531-bb4caa6b424d",
  },
  {
    key: "learning.education",
    label: "Education",
    category: "learning",
    imageSrc: "/onboarding/topics/learning.education.webp",
    alt: "Classroom desks ready for learning",
    unsplashId: "1509062522246-3755977927d7",
  },
  // Lifestyle & Community
  {
    key: "lifestyle.travel",
    label: "Travel",
    category: "lifestyle",
    imageSrc: "/onboarding/topics/lifestyle.travel.webp",
    alt: "Cinematic mountain landscape for wanderlust travel",
    unsplashId: "1506905925346-21bda4d32df4",
  },
  {
    key: "lifestyle.food",
    label: "Food & Cooking",
    category: "lifestyle",
    imageSrc: "/onboarding/topics/lifestyle.food.webp",
    alt: "Artfully plated food in warm kitchen light",
    unsplashId: "1504674900247-0877df9cc836",
  },
  {
    key: "lifestyle.fashion",
    label: "Fashion",
    category: "lifestyle",
    imageSrc: "/onboarding/topics/lifestyle.fashion.webp",
    alt: "Editorial fashion photography with bold styling",
    unsplashId: "1469334031218-e382a71b716b",
  },
  {
    key: "lifestyle.sports",
    label: "Sports",
    category: "lifestyle",
    imageSrc: "/onboarding/topics/lifestyle.sports.webp",
    alt: "Athlete in motion on a sports field",
    unsplashId: "1574629810360-7efbbe195018",
  },
  {
    key: "lifestyle.fitness",
    label: "Fitness",
    category: "lifestyle",
    imageSrc: "/onboarding/topics/lifestyle.fitness.webp",
    alt: "Gym weights and fitness training equipment",
    unsplashId: "1517836357463-d25dfeac3438",
  },
  {
    key: "lifestyle.pets",
    label: "Pets & Animals",
    category: "lifestyle",
    imageSrc: "/onboarding/topics/lifestyle.pets.webp",
    alt: "Friendly dog looking toward the camera",
    unsplashId: "1548199973-03cce0bbc87b",
  },
  {
    key: "lifestyle.outdoors",
    label: "Nature & Outdoors",
    category: "lifestyle",
    imageSrc: "/onboarding/topics/lifestyle.outdoors.webp",
    alt: "Forest trail through dense green outdoors",
    unsplashId: "1441974231531-c6227db76b6e",
  },
  // Building & Business
  {
    key: "building.startups",
    label: "Startups",
    category: "building",
    imageSrc: "/onboarding/topics/building.startups.webp",
    alt: "Startup team collaborating around a laptop",
    unsplashId: "1559136555-9303baea8ebd",
  },
  {
    key: "building.entrepreneurship",
    label: "Entrepreneurship",
    category: "building",
    imageSrc: "/onboarding/topics/building.entrepreneurship.webp",
    alt: "Entrepreneur planning with notebooks and coffee",
    unsplashId: "1454165804606-c3d57bc86b40",
  },
  {
    key: "building.content",
    label: "Content Creation",
    category: "building",
    imageSrc: "/onboarding/topics/building.content.webp",
    alt: "Content creator filming with camera and lights",
    unsplashId: "1492691527719-9d1e07e534b4",
  },
  {
    key: "building.products",
    label: "Product Building",
    category: "building",
    imageSrc: "/onboarding/topics/building.products.webp",
    alt: "Product sketches and prototype materials on a desk",
    unsplashId: "1556761175-b413da4baf72",
  },
  {
    key: "building.marketing",
    label: "Marketing",
    category: "building",
    imageSrc: "/onboarding/topics/building.marketing.webp",
    alt: "Marketing analytics dashboard on a laptop screen",
    unsplashId: "1460925895917-afdab827c52f",
  },
  {
    key: "building.finance",
    label: "Personal Finance",
    category: "building",
    imageSrc: "/onboarding/topics/building.finance.webp",
    alt: "Notebook budgeting and personal finance planning",
    unsplashId: "1579621970563-ebec7560ff3e",
  },
] as const satisfies readonly OnboardingTopic[];

export type TopicKey = (typeof ONBOARDING_TOPICS)[number]["key"];

export const TOPIC_BY_KEY: Record<TopicKey, OnboardingTopic> = Object.fromEntries(
  ONBOARDING_TOPICS.map((t) => [t.key, t]),
) as Record<TopicKey, OnboardingTopic>;

export function getTopic(key: TopicKey): OnboardingTopic {
  return TOPIC_BY_KEY[key];
}

export function allTopicKeys(): TopicKey[] {
  return ONBOARDING_TOPICS.map((t) => t.key);
}

/**
 * Prefer unseen keys; fill from remaining catalog if needed.
 * Deterministic-ish shuffle using simple seeded mix when seed provided.
 */
export function pickCollection(
  seen: ReadonlySet<string>,
  count: number,
  seed = Date.now(),
): TopicKey[] {
  const unseen = ONBOARDING_TOPICS.filter((t) => !seen.has(t.key)).map(
    (t) => t.key,
  );
  const seenKeys = ONBOARDING_TOPICS.filter((t) => seen.has(t.key)).map(
    (t) => t.key,
  );

  const shuffle = <T,>(arr: T[], s: number): T[] => {
    const out = [...arr];
    let state = s >>> 0;
    for (let i = out.length - 1; i > 0; i--) {
      state = (Math.imul(1664525, state) + 1013904223) >>> 0;
      const j = state % (i + 1);
      [out[i], out[j]] = [out[j], out[i]];
    }
    return out;
  };

  const pool = [
    ...shuffle(unseen, seed),
    ...shuffle(seenKeys, seed + 7),
  ];
  const picked: TopicKey[] = [];
  const used = new Set<string>();
  for (const key of pool) {
    if (used.has(key)) continue;
    used.add(key);
    picked.push(key);
    if (picked.length >= count) break;
  }
  return picked;
}

/** Deterministic scatter layout for a collection index. */
export type PolaroidLayout = {
  leftPct: number;
  topPct: number;
  rotate: number;
  z: number;
};

const DESKTOP_LAYOUTS: PolaroidLayout[] = [
  { leftPct: 2, topPct: 4, rotate: -9, z: 1 },
  { leftPct: 22, topPct: 2, rotate: 5, z: 2 },
  { leftPct: 44, topPct: 8, rotate: -4, z: 3 },
  { leftPct: 64, topPct: 3, rotate: 10, z: 4 },
  { leftPct: 6, topPct: 34, rotate: 7, z: 5 },
  { leftPct: 28, topPct: 30, rotate: -11, z: 6 },
  { leftPct: 48, topPct: 36, rotate: 3, z: 7 },
  { leftPct: 68, topPct: 32, rotate: -6, z: 8 },
  { leftPct: 10, topPct: 58, rotate: -5, z: 9 },
  { leftPct: 34, topPct: 54, rotate: 8, z: 10 },
  { leftPct: 54, topPct: 60, rotate: -8, z: 11 },
  { leftPct: 72, topPct: 52, rotate: 4, z: 12 },
];

const MOBILE_LAYOUTS: PolaroidLayout[] = [
  { leftPct: 4, topPct: 6, rotate: -8, z: 1 },
  { leftPct: 48, topPct: 2, rotate: 7, z: 2 },
  { leftPct: 12, topPct: 36, rotate: 5, z: 3 },
  { leftPct: 46, topPct: 40, rotate: -9, z: 4 },
];

export function layoutForIndex(
  index: number,
  mobile: boolean,
): PolaroidLayout {
  const table = mobile ? MOBILE_LAYOUTS : DESKTOP_LAYOUTS;
  return table[index % table.length]!;
}
