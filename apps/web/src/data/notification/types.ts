/**
 * Local Notification Center fixture types.
 * Aligned with services/notification domain + notification-api-plan — not wired.
 */

export type NotificationType = "MENTION" | "REPLY" | "INVITE" | "SYSTEM";

/** In-app lifecycle for preview. Prefer read_at over showing DELIVERED to members. */
export type NotificationInboxState = "PENDING" | "READ" | "CANCELLED";

export type PreferenceScopeType = "GLOBAL" | "COMMUNITY" | "CHANNEL";

export type DigestMode = "OFF" | "INSTANT" | "DAILY" | "WEEKLY";

export type QuietHours = {
  start: string; // "HH:mm"
  end: string;
  timezone: string;
};

export type NotificationPreference = {
  id: string;
  scopeType: PreferenceScopeType;
  communityId: string | null;
  channelId: string | null;
  muteUntil: string | null;
  mentionsOnly: boolean;
  deliverInApp: boolean;
  deliverEmail: boolean;
  quietHours: QuietHours | null;
  digestMode: DigestMode;
  version: number;
};

export type NotificationActor = {
  id: string;
  displayName: string;
  handle: string;
  lettermark: string;
};

export type NotificationTargetKind =
  | "MESSAGE"
  | "THREAD"
  | "COMMUNITY"
  | "CHANNEL"
  | "INVITE"
  | "SYSTEM";

export type NotificationTargetAccess =
  | "ALLOWED"
  | "RESTRICTED"
  | "DELETED"
  | "EXPIRED";

export type NotificationTarget = {
  kind: NotificationTargetKind;
  access: NotificationTargetAccess;
  communityId?: string;
  channelId?: string;
  channelName?: string;
  messageId?: string;
  threadRootId?: string;
  href?: string;
  previewTitle?: string;
  previewBody?: string;
};

export type SampleNotification = {
  id: string;
  type: NotificationType;
  communityId: string | null;
  channelId: string | null;
  actor: NotificationActor | null;
  title: string;
  bodyPreview: string;
  createdAt: string;
  readAt: string | null;
  /** Local inbox presentation; CANCELLED = dismissed. */
  state: NotificationInboxState;
  expiresAt: string | null;
  target: NotificationTarget;
  /** Richer SYSTEM / announce-like row. */
  featured?: boolean;
};

export type NotificationListFilter = "all" | "unread";

export type NotificationPresentationFilter =
  | "all"
  | "mentions"
  | "replies"
  | "community";

export type NotificationConnectionState =
  | "CONNECTED"
  | "RECONNECTING"
  | "OFFLINE";

export type EffectivePreference = {
  source: PreferenceScopeType | "DEFAULT";
  muteUntil: string | null;
  mentionsOnly: boolean;
  deliverInApp: boolean;
  deliverEmail: boolean;
  quietHours: QuietHours | null;
  digestMode: DigestMode;
  muted: boolean;
  label: string;
};
