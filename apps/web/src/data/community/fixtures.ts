/**
 * Deterministic Community CE01 sample worlds.
 * Refresh resets in-memory membership overlays (see community-preview-store).
 */

import type {
  CommunityWorld,
  InvitePreview,
  MembershipStatus,
  PreviewPersona,
} from "./types";

export const PREVIEW_PERSONA: PreviewPersona = {
  id: "persona-demo-01",
  displayName: "Nova Chen",
  handle: "novachen",
};

/** Baseline membership for the preview persona (before local mutations). */
export const INITIAL_MEMBERSHIP: Record<string, MembershipStatus> = {
  "cw-signal-lab": "ACTIVE",
  "cw-pixel-forge": "NONE",
  "cw-orbit-ai": "NONE",
  "cw-type-atelier": "PENDING",
  "cw-night-radio": "NONE",
  "cw-particle-club": "NONE",
  "cw-makers-loft": "NONE",
  "cw-vault-private": "NONE",
  "cw-invite-garden": "NONE",
  "cw-full-house": "NONE",
  "cw-banned-outpost": "BANNED",
};

export const COMMUNITY_WORLDS: CommunityWorld[] = [
  {
    id: "cw-signal-lab",
    slug: "signal-lab",
    name: "Signal Lab",
    description:
      "Builders trading notes on systems, observability, and thoughtful engineering craft.",
    lettermark: "S",
    accent: "workshop",
    visibility: "PUBLIC",
    joinPolicy: "OPEN",
    memberCount: 1284,
    memberLimit: null,
    topicKeys: ["tech", "tech.programming", "tech.cloud-devops"],
    topicCategory: "technology",
    coverImage: "/topics/tech.programming.webp",
    rules: [
      "Share reproducible notes, not drive-by hot takes.",
      "Credit sources when you remix diagrams or snippets.",
      "Keep #announcements for releases and scheduled talks.",
    ],
    publicChannels: [
      { id: "ch-sl-general", name: "general", slug: "general", channelType: "TEXT" },
      {
        id: "ch-sl-announce",
        name: "announcements",
        slug: "announcements",
        channelType: "ANNOUNCEMENT",
      },
      { id: "ch-sl-ops", name: "ops-notes", slug: "ops-notes", channelType: "TEXT" },
    ],
    featured: true,
  },
  {
    id: "cw-pixel-forge",
    slug: "pixel-forge",
    name: "Pixel Forge",
    description:
      "Indie makers shipping playful worlds — art drops, playtests, and late-night builds.",
    lettermark: "P",
    accent: "arcade",
    visibility: "PUBLIC",
    joinPolicy: "OPEN",
    memberCount: 892,
    memberLimit: null,
    topicKeys: ["gaming", "gaming.indie", "gaming.gamedev"],
    topicCategory: "gaming",
    coverImage: "/topics/gaming.indie.webp",
    rules: [
      "Critique the work, not the person.",
      "No unsolicited asset dumps without license notes.",
      "Spoilers belong behind clear tags.",
    ],
    publicChannels: [
      { id: "ch-pf-general", name: "general", slug: "general", channelType: "TEXT" },
      {
        id: "ch-pf-announce",
        name: "announcements",
        slug: "announcements",
        channelType: "ANNOUNCEMENT",
      },
      { id: "ch-pf-playtest", name: "playtest", slug: "playtest", channelType: "TEXT" },
    ],
  },
  {
    id: "cw-orbit-ai",
    slug: "orbit-ai",
    name: "Orbit AI",
    description:
      "Researchers and practitioners mapping evals, safety, and productized intelligence.",
    lettermark: "O",
    accent: "lab",
    visibility: "PUBLIC",
    joinPolicy: "APPROVAL",
    memberCount: 2103,
    memberLimit: null,
    topicKeys: ["tech.ai", "tech", "learning.science"],
    topicCategory: "technology",
    coverImage: "/topics/tech.ai.webp",
    rules: [
      "Disclose model vendors when sharing benchmarks.",
      "No leaked proprietary datasets.",
      "Safety discussions stay evidence-first.",
    ],
    publicChannels: [
      { id: "ch-oa-general", name: "general", slug: "general", channelType: "TEXT" },
      {
        id: "ch-oa-announce",
        name: "announcements",
        slug: "announcements",
        channelType: "ANNOUNCEMENT",
      },
    ],
    featured: true,
  },
  {
    id: "cw-type-atelier",
    slug: "type-atelier",
    name: "Type Atelier",
    description:
      "Editorial design circles — type studies, layout critiques, and quiet craft threads.",
    lettermark: "T",
    accent: "design",
    visibility: "PUBLIC",
    joinPolicy: "APPROVAL",
    memberCount: 640,
    memberLimit: null,
    topicKeys: ["design.uiux", "design.digital-art"],
    topicCategory: "design",
    coverImage: "/topics/design.uiux.webp",
    rules: [
      "Show process alongside finals.",
      "Ask before resharing portfolio pieces.",
      "Keep critique specific and kind.",
    ],
    publicChannels: [
      { id: "ch-ta-general", name: "general", slug: "general", channelType: "TEXT" },
      {
        id: "ch-ta-announce",
        name: "announcements",
        slug: "announcements",
        channelType: "ANNOUNCEMENT",
      },
      { id: "ch-ta-critique", name: "critique", slug: "critique", channelType: "TEXT" },
    ],
  },
  {
    id: "cw-night-radio",
    slug: "night-radio",
    name: "Night Radio",
    description:
      "Late listens, crate digging, and collaborative mixes across genres.",
    lettermark: "N",
    accent: "indie",
    visibility: "PUBLIC",
    joinPolicy: "OPEN",
    memberCount: 1550,
    memberLimit: null,
    topicKeys: ["entertainment.music"],
    topicCategory: "entertainment",
    coverImage: "/topics/entertainment.music.webp",
    rules: [
      "Credit artists when you drop tracks.",
      "Keep promo posts to the weekly thread.",
      "Respect volume — headphones first culture.",
    ],
    publicChannels: [
      { id: "ch-nr-general", name: "general", slug: "general", channelType: "TEXT" },
      {
        id: "ch-nr-announce",
        name: "announcements",
        slug: "announcements",
        channelType: "ANNOUNCEMENT",
      },
      { id: "ch-nr-live", name: "live-sets", slug: "live-sets", channelType: "LIVE" },
    ],
  },
  {
    id: "cw-particle-club",
    slug: "particle-club",
    name: "Particle Club",
    description:
      "Curious minds unpacking physics, astronomy, and the edges of science communication.",
    lettermark: "ℏ",
    accent: "open",
    visibility: "PUBLIC",
    joinPolicy: "OPEN",
    memberCount: 978,
    memberLimit: null,
    topicKeys: ["learning.science", "learning.astronomy", "learning.physics"],
    topicCategory: "learning",
    coverImage: "/topics/learning.astronomy.webp",
    rules: [
      "Cite papers or explain intuition clearly.",
      "No astrology as science framing.",
      "Questions from newcomers are welcome.",
    ],
    publicChannels: [
      { id: "ch-pc-general", name: "general", slug: "general", channelType: "TEXT" },
      {
        id: "ch-pc-announce",
        name: "announcements",
        slug: "announcements",
        channelType: "ANNOUNCEMENT",
      },
    ],
  },
  {
    id: "cw-makers-loft",
    slug: "makers-loft",
    name: "Makers' Loft",
    description:
      "Product builders shipping side projects — demos, feedback loops, and launch rituals.",
    lettermark: "M",
    accent: "applied",
    visibility: "PUBLIC",
    joinPolicy: "OPEN",
    memberCount: 734,
    memberLimit: null,
    topicKeys: ["building.products", "building.startups"],
    topicCategory: "building",
    coverImage: "/topics/building.products.webp",
    rules: [
      "Ship notes beat vaporware pitches.",
      "Feedback requests include a clear ask.",
      "No cold recruiting in #general.",
    ],
    publicChannels: [
      { id: "ch-ml-general", name: "general", slug: "general", channelType: "TEXT" },
      {
        id: "ch-ml-announce",
        name: "announcements",
        slug: "announcements",
        channelType: "ANNOUNCEMENT",
      },
    ],
  },
  {
    id: "cw-vault-private",
    slug: "vault-private",
    name: "The Vault",
    description:
      "A members-only research circle. Preview shows presence, not private channels.",
    lettermark: "V",
    accent: "workshop",
    visibility: "PRIVATE",
    joinPolicy: "INVITE_ONLY",
    memberCount: 86,
    memberLimit: 120,
    topicKeys: ["tech.opensource", "tech"],
    topicCategory: "technology",
    coverImage: "/topics/tech.opensource.webp",
    rules: [
      "What happens in The Vault stays in The Vault.",
      "Invites are personal — do not forward codes.",
    ],
    publicChannels: [],
  },
  {
    id: "cw-invite-garden",
    slug: "invite-garden",
    name: "Invite Garden",
    description:
      "A quiet creative commons reached through curated invites — grow slowly on purpose.",
    lettermark: "I",
    accent: "design",
    visibility: "PUBLIC",
    joinPolicy: "INVITE_ONLY",
    memberCount: 214,
    memberLimit: null,
    topicKeys: ["design.digital-art", "entertainment.music"],
    topicCategory: "design",
    coverImage: "/topics/design.digital-art.webp",
    rules: [
      "Invite with intention.",
      "Celebrate unfinished work.",
    ],
    publicChannels: [
      { id: "ch-ig-lobby", name: "lobby", slug: "lobby", channelType: "TEXT" },
    ],
  },
  {
    id: "cw-full-house",
    slug: "full-house",
    name: "Full House Studio",
    description:
      "A capped cohort studio — currently at capacity for demonstration.",
    lettermark: "F",
    accent: "arcade",
    visibility: "PUBLIC",
    joinPolicy: "OPEN",
    memberCount: 50,
    memberLimit: 50,
    topicKeys: ["gaming", "building.products"],
    topicCategory: "gaming",
    coverImage: "/topics/gaming.webp",
    rules: ["Waitlist opens when seats free up."],
    publicChannels: [
      { id: "ch-fh-general", name: "general", slug: "general", channelType: "TEXT" },
    ],
  },
  {
    id: "cw-banned-outpost",
    slug: "banned-outpost",
    name: "Outpost Echo",
    description:
      "Demo community where the preview persona is banned — join must fail closed.",
    lettermark: "E",
    accent: "indie",
    visibility: "PUBLIC",
    joinPolicy: "OPEN",
    memberCount: 412,
    memberLimit: null,
    topicKeys: ["tech"],
    topicCategory: "technology",
    coverImage: "/topics/tech.webp",
    rules: ["Moderation decisions are final in this preview."],
    publicChannels: [
      { id: "ch-eo-general", name: "general", slug: "general", channelType: "TEXT" },
    ],
  },
];

/** Fictitious invite codes for UI preview — not secrets. */
export const INVITE_PREVIEWS: InvitePreview[] = [
  {
    code: "demo-open",
    communityId: "cw-invite-garden",
    status: "VALID",
    requireApproval: false,
    expiresAt: "2099-12-31T00:00:00.000Z",
    usesRemaining: 12,
    maxUses: 25,
  },
  {
    code: "demo-approval",
    communityId: "cw-orbit-ai",
    status: "VALID",
    requireApproval: true,
    expiresAt: "2099-06-01T00:00:00.000Z",
    usesRemaining: 5,
    maxUses: 10,
  },
  {
    code: "demo-expired",
    communityId: "cw-pixel-forge",
    status: "EXPIRED",
    requireApproval: false,
    expiresAt: "2020-01-01T00:00:00.000Z",
    usesRemaining: 3,
    maxUses: 10,
  },
  {
    code: "demo-exhausted",
    communityId: "cw-night-radio",
    status: "EXHAUSTED",
    requireApproval: false,
    expiresAt: "2099-01-01T00:00:00.000Z",
    usesRemaining: 0,
    maxUses: 3,
  },
  {
    code: "demo-revoked",
    communityId: "cw-makers-loft",
    status: "REVOKED",
    requireApproval: false,
    expiresAt: null,
    usesRemaining: null,
    maxUses: null,
  },
];

export function communityById(id: string): CommunityWorld | undefined {
  return COMMUNITY_WORLDS.find((c) => c.id === id);
}

export function communityBySlug(slug: string): CommunityWorld | undefined {
  return COMMUNITY_WORLDS.find((c) => c.slug === slug);
}

export function inviteByCode(code: string): InvitePreview | undefined {
  return INVITE_PREVIEWS.find((i) => i.code === code);
}
