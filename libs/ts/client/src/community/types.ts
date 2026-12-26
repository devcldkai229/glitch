/**
 * Presentation models for Community CE01–CE04.
 * Wire DTOs: `src/lib/api/community-types.ts`. Mappers: `src/lib/community/mappers.ts`.
 *
 * Non-wire fields:
 * - `ChannelNode.unread` — Messaging-owned; never hydrate from #33
 */

import type { TopicCategory } from "./topic-category.ts";

export type CommunityVisibility = "PUBLIC" | "PRIVATE";
export type JoinPolicy = "OPEN" | "APPROVAL" | "INVITE_ONLY";
export type MembershipStatus = "NONE" | "ACTIVE" | "PENDING" | "BANNED";

export type ChannelType = "TEXT" | "ANNOUNCEMENT" | "LIVE" | "VOICE";
/** D1: INHERIT = community base permissions — no category override UI in v1. */
export type ChannelVisibility = "PUBLIC" | "PRIVATE" | "INHERIT";
export type ChannelState = "ACTIVE" | "ARCHIVED" | "DELETED";

export type PublicChannelPreview = {
  id: string;
  name: string;
  slug: string;
  channelType: ChannelType;
  /** Channel topic line, when the hosts set one. */
  topic?: string;
  /** Category the channel sits in (preview grouping). */
  categoryName?: string;
};

export type CommunityWorld = {
  id: string;
  slug: string;
  name: string;
  description: string;
  /** Short mark for emblem fallback */
  lettermark: string;
  /** Accent key for local surfaces (workshop, arcade, …) */
  accent: string;
  visibility: CommunityVisibility;
  joinPolicy: JoinPolicy;
  memberCount: number;
  memberLimit: number | null;
  /** Community settings.topic_keys (catalog keys, primary first). */
  topicKeys: string[];
  /** Category of the primary topic; null when the community has no topics. */
  topicCategory: TopicCategory | null;
  /** Uploaded banner URL ("" when none or not resolvable yet). */
  coverImage: string;
  /** Topic artwork (/topics/<key>.webp) used when there is no uploaded banner. */
  artwork: string | null;
  iconImage?: string;
  rules: string[];
  /** Channels visible on public/preview surfaces */
  publicChannels: PublicChannelPreview[];
  featured?: boolean;
};

export type CreateCommunityDraft = {
  name: string;
  slug: string;
  description: string;
  visibility: CommunityVisibility;
  joinPolicy: JoinPolicy;
  /** settings.topic_keys, primary first (at most 3). */
  topicKeys: string[];
  /** Not uploaded yet (Community has no icon/cover upload). */
  coverPreview: string | null;
  iconPreview: string | null;
};

/** Community API Plan §6 bits (presentation). */
export type PermissionBit =
  | "VIEW_CHANNEL"
  | "READ_HISTORY"
  | "SEND_MESSAGES"
  | "SEND_IN_THREADS"
  | "CREATE_THREADS"
  | "ADD_REACTIONS"
  | "ATTACH_FILES"
  | "EMBED_LINKS"
  | "MENTION_EVERYONE"
  | "MANAGE_MESSAGES"
  | "MANAGE_THREADS"
  | "MODERATE_MEMBERS"
  | "KICK_MEMBERS"
  | "BAN_MEMBERS"
  | "MANAGE_MEMBERS"
  | "CREATE_INVITE"
  | "MANAGE_INVITES"
  | "CHANGE_NICKNAME"
  | "MANAGE_NICKNAMES"
  | "MANAGE_CHANNELS"
  | "MANAGE_ROLES"
  | "MANAGE_COMMUNITY"
  | "VIEW_AUDIT_LOG"
  | "START_LIVE"
  | "ADMINISTRATOR"
  // Voice (GL-ADR-032), bits 25–30.
  | "CONNECT_VOICE"
  | "SPEAK"
  | "MUTE_MEMBERS"
  | "DEAFEN_MEMBERS"
  | "MOVE_MEMBERS"
  | "STREAM"
  | "SHARE_SCREEN"
  // Glints (GL-ADR-038), bits 32–33.
  | "PUBLISH_GLINTS"
  | "MANAGE_GLINTS";

export type OverrideState = "INHERIT" | "ALLOW" | "DENY";

export type MemberStatus = "ACTIVE" | "PENDING" | "LEFT" | "BANNED";

export type CommunityRole = {
  id: string;
  communityId: string;
  name: string;
  color: string;
  priority: number;
  isDefault: boolean;
  isManaged: boolean;
  allowBits: PermissionBit[];
  /** Wire `deny_bits`; empty when the API omits deny. */
  denyBits: PermissionBit[];
  memberCountApprox: number;
  version: number;
};

export type MemberRecord = {
  id: string;
  communityId: string;
  displayName: string;
  handle: string;
  nickname: string | null;
  lettermark: string;
  avatarSeed?: string | null;
  joinedAt: string;
  status: MemberStatus;
  roleIds: string[];
  mutedUntil: string | null;
  isOwner: boolean;
};

export type JoinRequest = {
  id: string;
  communityId: string;
  displayName: string;
  handle: string;
  lettermark: string;
  avatarSeed?: string | null;
  submittedAt: string;
  status: "PENDING" | "APPROVED" | "REJECTED";
};

export type BanRecord = {
  id: string;
  communityId: string;
  userId: string;
  displayName: string;
  handle: string;
  status: "ACTIVE" | "REVOKED" | "EXPIRED";
  reason: string;
  createdAt: string;
  expiresAt: string | null;
};

export type ChannelOverride = {
  id: string;
  communityId: string;
  channelId: string;
  principalType: "ROLE" | "MEMBER";
  principalId: string;
  bits: Partial<Record<PermissionBit, OverrideState>>;
};

export type CommunityPeopleBundle = {
  communityId: string;
  roles: CommunityRole[];
  members: MemberRecord[];
  joinRequests: JoinRequest[];
  bans: BanRecord[];
  overrides: ChannelOverride[];
};

/** CE04 — community admin / lifecycle (presentation). */
export type CommunityLifecycleState = "ACTIVE" | "ARCHIVED" | "DELETING";

export type CommunityAdminMeta = {
  communityId: string;
  name: string;
  slug: string;
  description: string;
  visibility: CommunityVisibility;
  joinPolicy: JoinPolicy;
  rules: string[];
  coverImage: string;
  iconImage?: string;
  /** Main language code ("" = not set); drives Discover language shelves. */
  primaryLanguage: string;
  ownerUserId: string;
  version: number;
  lifecycleState: CommunityLifecycleState;
};

export type ManagedInviteStatus =
  | "ACTIVE"
  | "REVOKED"
  | "EXPIRED"
  | "EXHAUSTED";

export type ManagedInvite = {
  id: string;
  communityId: string;
  /** Short non-secret prefix for list UI */
  codePrefix: string;
  status: ManagedInviteStatus;
  maxUses: number | null;
  usesRemaining: number | null;
  expiresAt: string | null;
  requireApproval: boolean;
  createdAt: string;
  creatorId: string;
};

export type InviteRedemption = {
  id: string;
  inviteId: string;
  communityId: string;
  redeemerDisplayName: string;
  redeemerHandle: string;
  redeemedAt: string;
};

export type OwnershipTransferState =
  | "PENDING"
  | "ACCEPTED"
  | "CANCELLED"
  | "EXPIRED";

export type OwnershipTransfer = {
  id: string;
  communityId: string;
  fromUserId: string;
  toUserId: string;
  state: OwnershipTransferState;
  createdAt: string;
  expiresAt: string;
  version: number;
};

export type AuditEvent = {
  id: string;
  communityId: string;
  actorId: string;
  actorLabel: string;
  action: string;
  resourceType: string;
  resourceId: string;
  summary: string;
  createdAt: string;
};

export type CommunityAdminBundle = {
  meta: CommunityAdminMeta;
  invites: ManagedInvite[];
  redemptions: InviteRedemption[];
  transfers: OwnershipTransfer[];
  audit: AuditEvent[];
  /** Ephemeral: raw codes from create — never rehydrated from list */
  revealedCodes: Record<string, string>;
};

export type CommunitySettingsDraft = {
  name: string;
  slug: string;
  description: string;
  visibility: CommunityVisibility;
  joinPolicy: JoinPolicy;
  rules: string[];
  coverImage: string;
  iconImage?: string;
  primaryLanguage: string;
  /** Snapshot version when draft was opened */
  baseVersion: number;
};

export type CategoryNode = {
  id: string;
  communityId: string;
  name: string;
  position: number;
  /** OCC version from tree #33 / create-category */
  version?: number;
  collapsedDefault?: boolean;
  archived?: boolean;
};

export type ChannelNode = {
  id: string;
  communityId: string;
  categoryId: string | null;
  name: string;
  slug: string;
  channelType: ChannelType;
  visibility: ChannelVisibility;
  topic: string;
  slowmodeSeconds: number;
  nsfw: boolean;
  retentionDays: number | null;
  /** VOICE seat cap (1..25); null = default 25. */
  userLimit?: number | null;
  state: ChannelState;
  position: number;
  /** Local / Messaging only — not returned by Community #33. */
  unread: boolean;
  version: number;
  /** From tree/detail wire; tree list may omit until detail fetch. */
  permissionVersion?: number;
};

export type WorkspaceMember = {
  id: string;
  communityId: string;
  displayName: string;
  handle: string;
  roleLabel: string;
  lettermark: string;
  avatarSeed?: string | null;
};

export type SampleReaction = {
  emoji: string;
  count: number;
  /** Local toggle — actor reacted in this session */
  me?: boolean;
  /** Reactor member ids from #11, loaded when the popover opens. */
  reactorIds?: string[];
};

/** Local connection chrome only — not Realtime Service. */
export type MessagingConnectionState =
  | "CONNECTED"
  | "RECONNECTING"
  | "CATCHING_UP"
  | "OFFLINE"
  | "SYNC_INTERRUPTED"
  | "ACCESS_REVOKED";

export type AttachmentScanState =
  | "PENDING"
  | "CLEAN"
  | "QUARANTINED"
  | "FAILED";

export type SampleAttachment =
  | {
      id?: string;
      kind: "image";
      src: string;
      alt: string;
      scanState?: AttachmentScanState;
    }
  | {
      id?: string;
      kind: "link_preview";
      url: string;
      title: string;
      description: string;
      domain: string;
      imageSrc?: string;
      scanState?: AttachmentScanState;
    }
  | {
      id?: string;
      kind: "code";
      language: string;
      code: string;
      scanState?: AttachmentScanState;
    }
  | {
      id?: string;
      kind: "file";
      filename: string;
      sizeLabel: string;
      /** Optional local path when a real asset exists */
      href?: string;
      scanState?: AttachmentScanState;
      /** Live Messaging asset: the URL is signed on demand (#25). */
      assetId?: string;
      mime?: string;
      width?: number | null;
      height?: number | null;
    };

export type SampleContentBlock =
  | { type: "heading"; text: string }
  | { type: "paragraph"; text: string }
  | { type: "list"; items: string[] };

/** Aligns Messaging plan §2 kind (presentation). */
export type MessageKind = "USER" | "SYSTEM" | "BOT";
export type MessageFormat = "PLAIN" | "MARKDOWN";
export type MessageStatus = "ACTIVE" | "DELETED" | "HIDDEN";
export type MessageSendState = "LOCAL" | "PENDING" | "FAILED";
export type MessageModerationState = "VISIBLE" | "PENDING" | "RESTRICTED";
export type ThreadState = "OPEN" | "LOCKED" | "ARCHIVED";

export type MessageReplyPreview = {
  id: string;
  seq: number;
  authorId: string;
  excerpt: string;
};

/** A sticker shown in a message (catalog metadata; files come from /api/stickers/file). */
export type MessageSticker = {
  id: string;
  packId: string;
  packName?: string;
  name: string;
  nameVi?: string;
  emoji?: string | null;
  animated: boolean;
  width: number;
  height: number;
};

export type SampleMessage = {
  /** Set for a sticker message (then body is usually empty). */
  sticker?: MessageSticker | null;
  id: string;
  channelId: string;
  authorId: string;
  body: string;
  createdAt: string;
  reactions: SampleReaction[];
  attachments: SampleAttachment[];
  pinned?: boolean;
  threadReplyCount?: number;
  /** Structured announcement / rich body */
  blocks?: SampleContentBlock[];
  mentions?: string[];
  /** Render an unread divider above this message */
  isUnreadBoundary?: boolean;
  /** Channel sequence (Messaging plan seq). Assigned when missing on hydrate. */
  seq?: number;
  clientMessageId?: string;
  kind?: MessageKind;
  format?: MessageFormat;
  status?: MessageStatus;
  version?: number;
  contentRevision?: number;
  editedAt?: string | null;
  deletedAt?: string | null;
  replyTo?: MessageReplyPreview | null;
  /** Null/undefined = main timeline root; set = thread reply (excluded from main list). */
  threadRootId?: string | null;
  sendState?: MessageSendState;
  moderationState?: MessageModerationState;
  /** The text was withheld from this viewer (hidden message). */
  redacted?: boolean;
  /** Local edit history for mod revisions viewer */
  revisions?: Array<{ revision: number; body: string; editedAt: string }>;
};

export type SampleThreadReply = {
  sticker?: MessageSticker | null;
  attachments?: SampleAttachment[];
  id: string;
  parentMessageId: string;
  authorId: string;
  body: string;
  createdAt: string;
  reactions: SampleReaction[];
  seq?: number;
  clientMessageId?: string;
  sendState?: MessageSendState;
  moderationState?: MessageModerationState;
  redacted?: boolean;
};

export type SampleThread = {
  id: string;
  channelId: string;
  rootMessageId: string;
  name: string;
  state: ThreadState;
  replyCount: number;
  lastReplySeq: number;
  createdById?: string;
  /** Live Messaging optimistic-concurrency version (If-Match on PATCH #17). */
  version?: number;
};

export type AttachmentDraft = {
  id: string;
  fileName: string;
  mime: string;
  sizeBytes: number;
  objectUrl: string;
  progress: number;
  scanState: AttachmentScanState;
  /** Live: the uploaded asset (#23/#24) to attach on send. */
  assetId?: string;
  /** Live: why the upload failed (already user-facing text). */
  error?: string;
};

/** Client-side composer limits (the plan limits come from Subscription; Messaging enforces). */
export type MessagingEntitlement = {
  maxBodyChars: number;
  maxAttachments: number;
  maxAttachmentBytes: number;
  maxEmojiKeys: number;
};

export const DEFAULT_MESSAGING_ENTITLEMENT: MessagingEntitlement = {
  maxBodyChars: 4000,
  maxAttachments: 10,
  maxAttachmentBytes: 8 * 1024 * 1024,
  maxEmojiKeys: 20,
};

export type CommunityWorkspaceBundle = {
  communityId: string;
  categories: CategoryNode[];
  channels: ChannelNode[];
  members: WorkspaceMember[];
  messages: SampleMessage[];
  threadReplies: SampleThreadReply[];
  /** Optional structured threads (plan-aligned). Derived from messages when empty. */
  threads?: SampleThread[];
  /** Per-channel last_read_seq (approximate unread). */
  lastReadSeq?: Record<string, number>;
  entitlement?: MessagingEntitlement;
  /** Live Messaging: the signed-in Identity user id (author of own messages). */
  actorId?: string;
  /** Live Messaging: every pin of a channel (may be older than the loaded page). */
  pinnedByChannel?: Record<string, SampleMessage[]>;
  /** Live Messaging: whether older history exists before the loaded page. */
  hasMoreBefore?: Record<string, boolean>;
};

export type ChannelFormDraft = {
  name: string;
  slug: string;
  channelType: ChannelType;
  categoryId: string | null;
  topic: string;
  visibility: ChannelVisibility;
  slowmodeSeconds: number;
  nsfw: boolean;
  retentionDays: number | null;
  /** VOICE only: seat cap 1..25; null = default 25. */
  userLimit?: number | null;
};
