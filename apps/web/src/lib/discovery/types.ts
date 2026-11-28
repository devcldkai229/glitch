/**
 * Home & Discover payloads (GL-ADR-033) as the BFF returns them to the UI.
 * Leaf module (types + pure helpers, node --test). Every section is optional:
 * the BFF omits a section with no real data instead of padding it.
 */

export type CardStats = {
  /** Distinct people who wrote in the last 7 days (null below 3: never shown as 0). */
  authors7d: number | null;
  messages7d: number | null;
  /** Week-over-week activity change (null when last week was too quiet to compare). */
  growthPct: number | null;
};

export type JoinPolicy = "OPEN" | "APPROVAL" | "INVITE_ONLY";

export type CommunityCard = {
  id: string;
  slug: string;
  name: string;
  description: string | null;
  memberCount: number;
  topicKeys: string[];
  language: string | null;
  joinPolicy: JoinPolicy | null;
  createdAt: string;
  iconUrl: string | null;
  bannerUrl: string | null;
  stats: CardStats;
};

export type LiveRoom = {
  channelId: string;
  channelName: string;
  community: CommunityCard;
  participants: number;
  cameras: number;
  screens: number;
  userLimit: number;
  full: boolean;
  activeSince: string;
  /** People you know in the room (Home only; from rosters you may see). */
  friendIds?: string[];
  /** You are a member (join directly) vs a public room of another community. */
  member: boolean;
};

export type ContinueItem = {
  community: CommunityCard;
  channelId: string;
  channelName: string;
  channelType: string;
  unread: number;
  lastActivityAt: string | null;
};

export type PersonItem = {
  userId: string;
  displayName: string;
  handle: string;
  avatarSeed: string | null;
  online: boolean | null;
  /** The voice room this friend is in, when you can see it. */
  inRoom?: { channelId: string; channelName: string; communitySlug: string; communityName: string };
};

export type MediaItem = {
  assetId: string;
  messageId: string;
  channelId: string;
  channelName: string;
  community: CommunityCard;
  width: number;
  height: number;
  createdAt: string;
  authorId: string;
};

export type ThreadItem = {
  threadId: string;
  name: string;
  replyCount: number;
  lastActivityAt: string;
  channelId: string;
  channelName?: string;
  community: { id: string; slug: string; name: string; topicKeys: string[] };
};

export type AnnouncementItem = {
  messageId: string;
  body: string;
  createdAt: string;
  authorId: string;
  channelId: string;
  channelName: string;
  community: CommunityCard;
  hasAttachments: boolean;
};

export type YourCommunity = CommunityCard & { unread: number; liveRooms: number };

export type ProfileLite = { displayName: string; handle: string; avatarSeed: string | null };

export type HomePayload = {
  interests: string[];
  spotlight?: CommunityCard[];
  live?: LiveRoom[];
  continue?: ContinueItem[];
  people?: PersonItem[];
  highlights?: MediaItem[];
  discussions?: ThreadItem[];
  announcements?: AnnouncementItem[];
  communities?: YourCommunity[];
  trending?: ThreadItem[];
  recommended?: CommunityCard[];
  profiles: Record<string, ProfileLite>;
  /** Sources that failed (the page still renders the rest). */
  degraded: string[];
};

export type TopicPulse = {
  topicKey: string;
  category: string;
  communities: number;
  activeCommunities24h: number;
  activity24h: number;
  activity7d: number;
  spark: number[];
  top: CommunityCard[];
};

export type LanguageShelf = { language: string; communities: number; items: CommunityCard[] };

export type Collection = { key: string; items: CommunityCard[] };

export type DiscoverPayload = {
  interests: string[];
  featured?: CommunityCard[];
  forYou?: CommunityCard[];
  live?: LiveRoom[];
  pulse?: TopicPulse[];
  discussions?: ThreadItem[];
  rising?: CommunityCard[];
  gems?: CommunityCard[];
  languages?: LanguageShelf[];
  collections?: Collection[];
  newest?: CommunityCard[];
  joinedIds: string[];
  degraded: string[];
};

export type TopicWorldPayload = {
  topicKey: string;
  category: string;
  pulse: TopicPulse | null;
  trending?: CommunityCard[];
  rising?: CommunityCard[];
  newest?: CommunityCard[];
  discussions?: ThreadItem[];
  live?: LiveRoom[];
  languages?: { language: string; communities: number }[];
  related: string[];
  joinedIds: string[];
  degraded: string[];
};
