/**
 * Presentation types for the authenticated Home — Community Activity Hub.
 * Fixtures only; replace sources later without redesigning the UI.
 */

export type HomeUser = {
  id: string;
  displayName: string;
  username: string;
  email: string;
  /** DiceBear data URI or static avatar URL */
  avatar: string;
  /** Onboarding topic keys, e.g. tech, gaming, tech.ai */
  interests: string[];
};

export type CommunityPreview = {
  id: string;
  name: string;
  description: string;
  category: string;
  /** Single letter or short mark for the emblem (fallback) */
  lettermark: string;
  /** CSS gradient / surface accent key */
  accent: string;
  topicKeys: string[];
  isJoined: boolean;
  memberCount: number;
  featured?: boolean;
  /** Optional cover from /topics/*.webp */
  coverImage?: string;
  /** Illustrative unread activity count for rail / sidebar */
  unreadCount?: number;
  /** Community slug when sourced from live #6 (for Open links) */
  slug?: string;
};

export type ConversationPreview = {
  id: string;
  communityId: string;
  channelId: string;
  channelName: string;
  authorName: string;
  messagePreview: string;
  /** ISO timestamp — relative formatting happens in the UI */
  lastActivityAt: string;
  unreadCount: number;
  hasThread?: boolean;
};

export type ActivityPreview = {
  id: string;
  type: "mention" | "reply" | "invitation" | "thread";
  title: string;
  description: string;
  communityId?: string;
  channelName?: string;
  createdAt: string;
};

export type HomeDataset = {
  user: HomeUser;
  communities: CommunityPreview[];
  conversations: ConversationPreview[];
  discover: CommunityPreview[];
  activity: ActivityPreview[];
};

export type ActivityTab = "highlights" | "my-communities" | "discover";

export type ActivityAuthor = {
  id: string;
  displayName: string;
  username: string;
  avatar: string;
};

export type ActivityMedia = {
  src: string;
  alt: string;
};

export type ReactionSummary = {
  emoji: string;
  count: number;
};

type ActivityBase = {
  id: string;
  communityId: string;
  topicKeys: string[];
  /** Only public fixtures in this prototype */
  visibility: "public";
  createdAt: string;
  unread?: boolean;
};

export type FeaturedSpotlight = {
  id: string;
  communityId: string;
  channelName: string;
  topicKeys: string[];
  eyebrow: string;
  headline: string;
  body: string;
  coverImage: string;
  coverAlt: string;
  reactions: ReactionSummary[];
  createdAt: string;
};

export type AnnouncementActivity = ActivityBase & {
  type: "announcement";
  author: ActivityAuthor;
  channelName: string;
  title: string;
  body: string;
  attachment?: ActivityMedia;
  reactions: ReactionSummary[];
  replyCount: number;
};

export type DiscussionHighlightActivity = ActivityBase & {
  type: "discussion";
  author: ActivityAuthor;
  channelName: string;
  title: string;
  excerpt: string;
  quotedReply?: string;
  quotedAuthor?: string;
  replyCount: number;
  participantNames: string[];
  reactions: ReactionSummary[];
};

export type AttachmentActivity = ActivityBase & {
  type: "attachment";
  author: ActivityAuthor;
  channelName: string;
  title: string;
  body: string;
  images: ActivityMedia[];
  reactions: ReactionSummary[];
  replyCount: number;
};

export type CompactActivity = ActivityBase & {
  type: "compact";
  author: ActivityAuthor;
  channelName: string;
  description: string;
};

export type CommunityDiscoveryActivity = ActivityBase & {
  type: "discovery";
  /** Target community to explore (may be in discover list) */
  targetCommunityId: string;
  blurb: string;
};

export type CommunityActivity =
  | AnnouncementActivity
  | DiscussionHighlightActivity
  | AttachmentActivity
  | CompactActivity
  | CommunityDiscoveryActivity;

/** @deprecated Prefer ActivityTab — kept alias during migration checks */
export type FeedTab = ActivityTab;
/** @deprecated Prefer CommunityActivity */
export type FeedItem = CommunityActivity;
export type FeedAuthor = ActivityAuthor;
export type FeedMedia = ActivityMedia;
