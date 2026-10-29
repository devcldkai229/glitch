import { dicebearPreviewUrl } from "@/lib/dicebear";

import type {
  ActivityAuthor,
  ActivityTab,
  CommunityActivity,
  FeaturedSpotlight,
} from "./types";

const maya: ActivityAuthor = {
  id: "user_maya",
  displayName: "Maya Chen",
  username: "mayachen",
  avatar: dicebearPreviewUrl("aurora"),
};

const noah: ActivityAuthor = {
  id: "user_noah",
  displayName: "Noah Park",
  username: "noahpark",
  avatar: dicebearPreviewUrl("ember"),
};

const iris: ActivityAuthor = {
  id: "user_iris",
  displayName: "Iris Okonkwo",
  username: "irisok",
  avatar: dicebearPreviewUrl("quartz"),
};

const sam: ActivityAuthor = {
  id: "user_sam",
  displayName: "Sam Rivera",
  username: "samr",
  avatar: dicebearPreviewUrl("willow"),
};

const jordan: ActivityAuthor = {
  id: "user_jordan",
  displayName: "Jordan Lee",
  username: "jlee",
  avatar: dicebearPreviewUrl("flux"),
};

const rina: ActivityAuthor = {
  id: "user_rina",
  displayName: "Rina Sato",
  username: "rinas",
  avatar: dicebearPreviewUrl("harbor"),
};

/** Featured spotlights for the Highlights hero carousel. */
export const featuredSpotlights: FeaturedSpotlight[] = [
  {
    id: "spot_arcade_playtest",
    communityId: "comm_arcade",
    channelName: "game-announcements",
    topicKeys: ["gaming"],
    eyebrow: "Community spotlight",
    headline: "The next playtest is almost here.",
    body: "Our indie team is opening its latest build for community feedback. Take a look at what we've been making — neon alley map, co-op drop, and a lighting pass worth arguing about.",
    coverImage: "/topics/gaming.indie.webp",
    coverAlt: "Indie game atmosphere with neon lighting",
    reactions: [
      { emoji: "🔥", count: 42 },
      { emoji: "🎮", count: 28 },
      { emoji: "👀", count: 19 },
    ],
    createdAt: "2026-10-23T09:00:00.000Z",
  },
  {
    id: "spot_workshop_build",
    communityId: "comm_workshop",
    channelName: "announcements",
    topicKeys: ["tech", "tech.programming"],
    eyebrow: "Community spotlight",
    headline: "We're opening the next community build session.",
    body: "Bring a half-finished prototype. We'll pair up, ship a thin vertical slice, and leave sticky-note feedback before the weekend.",
    coverImage: "/topics/tech.programming.webp",
    coverAlt: "Developer workspace with code on a laptop screen",
    reactions: [
      { emoji: "🛠️", count: 31 },
      { emoji: "✨", count: 16 },
    ],
    createdAt: "2026-10-22T18:00:00.000Z",
  },
  {
    id: "spot_lab_bench",
    communityId: "comm_modellab",
    channelName: "ai-research",
    topicKeys: ["tech.ai"],
    eyebrow: "Community spotlight",
    headline: "What actually makes an AI benchmark useful?",
    body: "Model Lab is hosting an open critique of our evaluation board — latency looks fine, but faithfulness still dips on long citations.",
    coverImage: "/topics/tech.ai.webp",
    coverAlt: "Abstract luminous network suggesting machine intelligence",
    reactions: [
      { emoji: "🧠", count: 37 },
      { emoji: "📊", count: 22 },
    ],
    createdAt: "2026-10-22T15:30:00.000Z",
  },
];

/** Highlights — mixed curated activity with visual rhythm. */
export const highlightsFeed: CommunityActivity[] = [
  {
    id: "hl_maya_bip",
    type: "compact",
    communityId: "comm_workshop",
    channelName: "build-in-public",
    topicKeys: ["tech", "tech.programming"],
    visibility: "public",
    createdAt: "2026-10-23T11:40:00.000Z",
    unread: true,
    author: maya,
    description:
      "Maya shared an updated navigation prototype and asked for feedback before locking the layout.",
  },
  {
    id: "hl_sam_showcase",
    type: "attachment",
    communityId: "comm_design",
    channelName: "showcase",
    topicKeys: ["design"],
    visibility: "public",
    createdAt: "2026-10-22T22:10:00.000Z",
    author: sam,
    title: "A new interface concept from the community",
    body: "Tightened type scale and gave media more room. Same content, less dashboard energy — before and after.",
    images: [
      {
        src: "/topics/design.uiux.webp",
        alt: "UI design mockups on a desk",
      },
      {
        src: "/topics/design.graphic.webp",
        alt: "Graphic design color study",
      },
    ],
    reactions: [
      { emoji: "❤️", count: 91 },
      { emoji: "👏", count: 34 },
    ],
    replyCount: 28,
  },
  {
    id: "hl_discover_osc",
    type: "discovery",
    communityId: "comm_workshop",
    targetCommunityId: "comm_opensource",
    topicKeys: ["tech"],
    visibility: "public",
    createdAt: "2026-10-23T09:00:00.000Z",
    blurb:
      "Adjacent to The Workshop if you want mentor hours, release notes, and honest postmortems.",
  },
  {
    id: "hl_iris_bench",
    type: "discussion",
    communityId: "comm_modellab",
    channelName: "ai-research",
    topicKeys: ["tech.ai"],
    visibility: "public",
    createdAt: "2026-10-23T10:05:00.000Z",
    unread: true,
    author: iris,
    title: "What actually makes an AI benchmark useful?",
    excerpt:
      "We compared three evaluation suites on the same retrieval task. Latency looks fine, but faithfulness still dips on long citations.",
    quotedReply:
      "The interesting part isn't the headline score — it's where citations quietly fail.",
    quotedAuthor: "Kai",
    replyCount: 17,
    participantNames: ["Iris", "Alex", "Kai"],
    reactions: [
      { emoji: "💡", count: 24 },
      { emoji: "👍", count: 18 },
    ],
  },
  {
    id: "hl_noah_announce",
    type: "announcement",
    communityId: "comm_arcade",
    channelName: "game-announcements",
    topicKeys: ["gaming"],
    visibility: "public",
    createdAt: "2026-10-23T08:20:00.000Z",
    author: noah,
    title: "Co-op challenge drops tonight",
    body: "New map reads like a neon alley — we'll stream a casual run if two more people join. Bring a headset.",
    attachment: {
      src: "/topics/gaming.webp",
      alt: "Atmospheric gaming setup with monitor glow",
    },
    reactions: [
      { emoji: "🎮", count: 63 },
      { emoji: "🔥", count: 21 },
    ],
    replyCount: 21,
  },
  {
    id: "hl_jordan_cli",
    type: "compact",
    communityId: "comm_workshop",
    channelName: "show-and-tell",
    topicKeys: ["tech"],
    visibility: "public",
    createdAt: "2026-10-22T19:45:00.000Z",
    author: jordan,
    description:
      "Jordan open-sourced a CLI that syncs local fixtures with BFF contracts — README has a 3-minute walkthrough.",
  },
  {
    id: "hl_rina_papers",
    type: "discussion",
    communityId: "comm_modellab",
    channelName: "papers",
    topicKeys: ["tech.ai"],
    visibility: "public",
    createdAt: "2026-10-22T16:30:00.000Z",
    author: rina,
    title: "Reading group: tool-use evals",
    excerpt:
      "Tomorrow we're unpacking a short paper on tool-use evaluations. Bring one question, leave with better skepticism.",
    replyCount: 9,
    participantNames: ["Rina", "Iris"],
    reactions: [{ emoji: "📚", count: 12 }],
  },
];

/** My Communities — activity from joined spaces only. */
export const myCommunitiesFeed: CommunityActivity[] = [
  {
    id: "mc_workshop_announce",
    type: "announcement",
    communityId: "comm_workshop",
    channelName: "announcements",
    topicKeys: ["tech"],
    visibility: "public",
    createdAt: "2026-10-23T11:00:00.000Z",
    unread: true,
    author: jordan,
    title: "Standup focus: feed tabs",
    body: "Shipping activity tabs today. Looking for a second pair of eyes on the Highlights ranking helper before we merge.",
    reactions: [
      { emoji: "✅", count: 11 },
      { emoji: "👀", count: 7 },
    ],
    replyCount: 5,
  },
  {
    id: "mc_lab_board",
    type: "attachment",
    communityId: "comm_modellab",
    channelName: "ai-lab",
    topicKeys: ["tech.ai"],
    visibility: "public",
    createdAt: "2026-10-23T08:45:00.000Z",
    author: iris,
    title: "Evaluation board is up",
    body: "Left: baseline retrieval. Right: tool-augmented run. The gap on citation faithfulness is the interesting part — not the headline scores.",
    images: [
      {
        src: "/topics/tech.ai.webp",
        alt: "Abstract luminous network suggesting machine intelligence",
      },
    ],
    reactions: [
      { emoji: "🔬", count: 76 },
      { emoji: "💬", count: 19 },
    ],
    replyCount: 19,
  },
  {
    id: "mc_arcade_jam",
    type: "announcement",
    communityId: "comm_arcade",
    channelName: "events",
    topicKeys: ["gaming"],
    visibility: "public",
    createdAt: "2026-10-22T23:10:00.000Z",
    author: noah,
    title: "Friday night jam",
    body: "Bring a half-finished mechanic. We'll playtest in pairs and write one sticky note of feedback each.",
    attachment: {
      src: "/topics/gaming.pc.webp",
      alt: "PC gaming keyboard and RGB lighting",
    },
    reactions: [
      { emoji: "🕹️", count: 44 },
      { emoji: "🙌", count: 15 },
    ],
    replyCount: 11,
  },
  {
    id: "mc_design_motion",
    type: "attachment",
    communityId: "comm_design",
    channelName: "showcase",
    topicKeys: ["design"],
    visibility: "public",
    createdAt: "2026-10-22T12:40:00.000Z",
    author: sam,
    title: "Motion study — tab underline",
    body: "Short spring on the active tab. Reduced-motion falls back to a crossfade.",
    images: [
      {
        src: "/topics/design.animation.webp",
        alt: "Animation frames on a design board",
      },
    ],
    reactions: [
      { emoji: "✨", count: 58 },
      { emoji: "👍", count: 14 },
    ],
    replyCount: 7,
  },
  {
    id: "mc_maya_thread",
    type: "discussion",
    communityId: "comm_workshop",
    channelName: "build-in-public",
    topicKeys: ["tech"],
    visibility: "public",
    createdAt: "2026-10-23T11:50:00.000Z",
    author: maya,
    title: "Empty state copy debate",
    excerpt:
      "Narrowed the empty state. Still debating whether Create Community belongs above the fold.",
    quotedReply: "Keep Create quieter — discovery interludes already cover it.",
    quotedAuthor: "Alex",
    replyCount: 6,
    participantNames: ["Maya", "Alex"],
    reactions: [{ emoji: "💬", count: 8 }],
  },
  {
    id: "mc_sam_compact",
    type: "compact",
    communityId: "comm_design",
    channelName: "critique",
    topicKeys: ["design"],
    visibility: "public",
    createdAt: "2026-10-22T21:30:00.000Z",
    author: sam,
    description:
      "Sam posted three sidebar layout options — Option B keeps Continue Conversations quiet so the stream stays primary.",
  },
];

/** Discover — communities you haven't joined + interludes. */
export const discoverFeed: CommunityActivity[] = [
  {
    id: "ds_osc",
    type: "discovery",
    communityId: "comm_opensource",
    targetCommunityId: "comm_opensource",
    topicKeys: ["tech"],
    visibility: "public",
    createdAt: "2026-10-23T10:00:00.000Z",
    blurb:
      "Ship together, learn in the open, and mentor new maintainers — calm pace, honest release notes.",
  },
  {
    id: "ds_indie",
    type: "discovery",
    communityId: "comm_indie",
    targetCommunityId: "comm_indie",
    topicKeys: ["gaming"],
    visibility: "public",
    createdAt: "2026-10-23T09:30:00.000Z",
    blurb:
      "Solo and small-team builders sharing builds, playtests, and honest timelines.",
  },
  {
    id: "ds_applied",
    type: "discovery",
    communityId: "comm_applied_ai",
    targetCommunityId: "comm_applied_ai",
    topicKeys: ["tech.ai"],
    visibility: "public",
    createdAt: "2026-10-23T08:00:00.000Z",
    blurb:
      "Practical experiments at the edge of models and products — less theory theater, more shipping notes.",
  },
  {
    id: "ds_indie_attach",
    type: "attachment",
    communityId: "comm_indie",
    channelName: "show-builds",
    topicKeys: ["gaming"],
    visibility: "public",
    createdAt: "2026-10-22T18:00:00.000Z",
    author: noah,
    title: "Boss fight still frame",
    body: "Lighting pass on an indie prototype. Not a trailer — a moodboard frame for feedback.",
    images: [
      {
        src: "/topics/gaming.console.webp",
        alt: "Console gaming controller and screen glow",
      },
      {
        src: "/topics/gaming.rpg.webp",
        alt: "Fantasy RPG game atmosphere",
      },
    ],
    reactions: [
      { emoji: "👾", count: 52 },
      { emoji: "❤️", count: 29 },
    ],
    replyCount: 14,
  },
  {
    id: "ds_osc_discuss",
    type: "discussion",
    communityId: "comm_opensource",
    channelName: "maintainers",
    topicKeys: ["tech"],
    visibility: "public",
    createdAt: "2026-10-22T14:00:00.000Z",
    author: jordan,
    title: "First-time contributor office hours",
    excerpt:
      "We'll walk through a good first PR: tests, docs, and how to ask for review without apology spam.",
    replyCount: 22,
    participantNames: ["Jordan", "Maya", "Priya"],
    reactions: [{ emoji: "🌱", count: 41 }],
  },
];

export function activityForTab(tab: ActivityTab): CommunityActivity[] {
  switch (tab) {
    case "my-communities":
      return myCommunitiesFeed;
    case "discover":
      return discoverFeed;
    case "highlights":
    default:
      return highlightsFeed;
  }
}

/** All activity items for sheet lookup. */
export function allActivityItems(): CommunityActivity[] {
  return [...highlightsFeed, ...myCommunitiesFeed, ...discoverFeed];
}

export const ACTIVITY_FILTERS = [
  { key: null as string | null, label: "All" },
  { key: "tech", label: "Technology" },
  { key: "gaming", label: "Gaming" },
  { key: "tech.ai", label: "Artificial Intelligence" },
] as const;

/** @deprecated Prefer activityForTab */
export const feedForTab = activityForTab;
/** @deprecated Prefer highlightsFeed */
export const forYouFeed = highlightsFeed;
