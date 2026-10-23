import { dicebearPreviewUrl } from "@/lib/dicebear";

import type {
  ActivityPreview,
  CommunityPreview,
  ConversationPreview,
  HomeDataset,
  HomeUser,
} from "./types";

/** Fixed reference time for relative labels in UI demos. */
export const HOME_FIXTURE_NOW = "2026-10-23T12:00:00.000Z";

export const homeUser: HomeUser = {
  id: "user_alex",
  displayName: "Alex Morgan",
  username: "alexmorgan",
  email: "alex@example.com",
  avatar: dicebearPreviewUrl("nexus"),
  interests: ["tech", "gaming", "tech.ai"],
};

const joinedCommunities: CommunityPreview[] = [
  {
    id: "comm_workshop",
    name: "The Workshop",
    description: "A space to build, share, and learn in public.",
    category: "Technology / Programming",
    lettermark: "W",
    accent: "workshop",
    topicKeys: ["tech", "tech.programming"],
    isJoined: true,
    memberCount: 1842,
    featured: true,
    unreadCount: 4,
    coverImage: "/topics/tech.programming.webp",
  },
  {
    id: "comm_arcade",
    name: "Pixel Arcade",
    description: "Games, good company, and everything in between.",
    category: "Gaming",
    lettermark: "P",
    accent: "arcade",
    topicKeys: ["gaming"],
    isJoined: true,
    memberCount: 3201,
    unreadCount: 2,
    coverImage: "/topics/gaming.indie.webp",
  },
  {
    id: "comm_modellab",
    name: "Model Lab",
    description: "Explore ideas, experiments, and emerging tools.",
    category: "Artificial Intelligence",
    lettermark: "M",
    accent: "lab",
    topicKeys: ["tech.ai"],
    isJoined: true,
    memberCount: 956,
    unreadCount: 1,
    coverImage: "/topics/tech.ai.webp",
  },
  {
    id: "comm_design",
    name: "Design Commons",
    description: "For people who care about the details.",
    category: "Design",
    lettermark: "D",
    accent: "design",
    topicKeys: ["design"],
    isJoined: true,
    memberCount: 1120,
    unreadCount: 0,
    coverImage: "/topics/design.uiux.webp",
  },
];

const conversations: ConversationPreview[] = [
  {
    id: "conv_maya_bip",
    communityId: "comm_workshop",
    channelId: "ch_build_in_public",
    channelName: "build-in-public",
    authorName: "Maya",
    messagePreview:
      "I pushed the new prototype. Would love some feedback on the navigation.",
    lastActivityAt: "2026-10-23T11:42:00.000Z",
    unreadCount: 3,
    hasThread: true,
  },
  {
    id: "conv_noah_game",
    communityId: "comm_arcade",
    channelId: "ch_game_room",
    channelName: "game-room",
    authorName: "Noah",
    messagePreview: "Anyone trying the new co-op challenge tonight?",
    lastActivityAt: "2026-10-23T10:15:00.000Z",
    unreadCount: 1,
  },
  {
    id: "conv_iris_ai",
    communityId: "comm_modellab",
    channelId: "ch_ai_lab",
    channelName: "ai-lab",
    authorName: "Iris",
    messagePreview:
      "The latest evaluation results look promising. Sharing the comparison shortly.",
    lastActivityAt: "2026-10-23T08:50:00.000Z",
    unreadCount: 0,
    hasThread: true,
  },
  {
    id: "conv_sam_design",
    communityId: "comm_design",
    channelId: "ch_critique",
    channelName: "critique",
    authorName: "Sam",
    messagePreview: "Posted three layout options — keen for a quick pass.",
    lastActivityAt: "2026-10-22T21:30:00.000Z",
    unreadCount: 0,
  },
];

const discover: CommunityPreview[] = [
  {
    id: "comm_opensource",
    name: "Open Source Circle",
    description: "Ship together, learn in the open, and mentor new maintainers.",
    category: "Technology",
    lettermark: "O",
    accent: "open",
    topicKeys: ["tech"],
    isJoined: false,
    memberCount: 4102,
    coverImage: "/topics/tech.opensource.webp",
  },
  {
    id: "comm_indie",
    name: "Indie Game Collective",
    description: "Solo and small-team builders sharing builds, playtests, and tips.",
    category: "Gaming",
    lettermark: "I",
    accent: "indie",
    topicKeys: ["gaming"],
    isJoined: false,
    memberCount: 2788,
    coverImage: "/topics/gaming.gamedev.webp",
  },
  {
    id: "comm_applied_ai",
    name: "Applied AI Society",
    description: "Practical experiments at the edge of models and products.",
    category: "Artificial Intelligence",
    lettermark: "A",
    accent: "applied",
    topicKeys: ["tech.ai"],
    isJoined: false,
    memberCount: 1654,
    coverImage: "/topics/tech.ai.webp",
  },
];

const activity: ActivityPreview[] = [
  {
    id: "act_reply_maya",
    type: "reply",
    title: "Maya replied to your discussion",
    description: "The Workshop · #build-in-public",
    communityId: "comm_workshop",
    channelName: "build-in-public",
    createdAt: "2026-10-23T11:45:00.000Z",
  },
  {
    id: "act_mention_iris",
    type: "mention",
    title: "You were mentioned in #ai-lab",
    description: "Model Lab",
    communityId: "comm_modellab",
    channelName: "ai-lab",
    createdAt: "2026-10-23T09:12:00.000Z",
  },
  {
    id: "act_invite_builders",
    type: "invitation",
    title: "New invitation",
    description: "Join Product Builders",
    createdAt: "2026-10-22T18:00:00.000Z",
  },
  {
    id: "act_thread_sam",
    type: "thread",
    title: "Thread updated in #critique",
    description: "Design Commons",
    communityId: "comm_design",
    channelName: "critique",
    createdAt: "2026-10-22T21:35:00.000Z",
  },
];

/** Returning member with conversations, communities, and activity. */
export const returningHomeDataset: HomeDataset = {
  user: homeUser,
  communities: joinedCommunities,
  conversations,
  discover,
  activity,
};

/** Completed onboarding, no communities joined yet. */
export const newUserHomeDataset: HomeDataset = {
  user: homeUser,
  communities: [],
  conversations: [],
  discover,
  activity: [],
};

export function getHomeDataset(view: "returning" | "new"): HomeDataset {
  return view === "new" ? newUserHomeDataset : returningHomeDataset;
}

export function communityById(
  dataset: HomeDataset,
  id: string,
): CommunityPreview | undefined {
  return (
    dataset.communities.find((c) => c.id === id) ??
    dataset.discover.find((c) => c.id === id)
  );
}
