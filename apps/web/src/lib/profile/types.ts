/**
 * Profile view types aligned with Identity domain enums / field names.
 */

import type { TopicKey } from "@/data/onboarding/topics";

export type ProfileVisibility = "PUBLIC" | "PRIVATE" | "UNLISTED";
export type UserStatus = "ACTIVE" | "SUSPENDED" | "DEACTIVATED" | "DELETION_PENDING" | "DELETED";
export type DigestFrequency = "OFF" | "INSTANT" | "DAILY" | "WEEKLY";
export type BlockReason = "USER_CHOICE" | "SAFETY";
export type DeletionState =
  | "REQUESTED"
  | "SCHEDULED"
  | "PROCESSING"
  | "PAUSED_LEGAL_HOLD"
  | "COMPLETED"
  | "FAILED";
export type SessionStatus = "ACTIVE" | "REVOKED" | "EXPIRED";

export type ProfileAvatar =
  | {
      kind: "DICEBEAR";
      style: string;
      seed: string;
      previewUrl: string;
    }
  | {
      kind: "OBJECT";
      previewUrl: string;
      /** In-memory only; revoked on replace/reset. */
      objectUrl?: string;
      /** A newly chosen image, uploaded to S3 when the profile is saved. */
      file?: File;
    };

export type ProfileIdentity = {
  id: string;
  displayName: string;
  handle: string;
  bio: string;
  locale: string;
  timezone: string;
  status: UserStatus;
  visibility: ProfileVisibility;
  createdAt: string;
  avatar: ProfileAvatar;
  interests: TopicKey[];
};

export type ProfilePreferences = {
  allow_dm: boolean;
  allow_mentions: boolean;
  allow_discovery: boolean;
  allow_behavior_tracking: boolean;
  allow_ai_features: boolean;
  allow_model_training: boolean;
  safety_filter_level: 0 | 1 | 2 | 3;
  notify_push: boolean;
  notify_email: boolean;
  digest_frequency: DigestFrequency;
  /** Optimistic concurrency — required for PATCH /me/preferences. */
  version: number;
};

export type BlockedUser = {
  id: string;
  displayName: string;
  handle: string;
  avatarSeed: string | null;
  blockedAt: string;
  expiresAt: string | null;
  reason_code: BlockReason;
};

export type SessionAudit = {
  id: string;
  deviceLabel: string;
  startedAt: string;
  lastActivityAt: string;
  status: SessionStatus;
  isCurrent: boolean;
};

export type ProfileState = {
  identity: ProfileIdentity;
  preferences: ProfilePreferences;
  blockedUsers: BlockedUser[];
  sessions: SessionAudit[];
};

/** Empty state shown until Identity answers (never sample data). */
export function emptyProfileState(): ProfileState {
  return {
    identity: {
      id: "",
      displayName: "",
      handle: "",
      bio: "",
      locale: "en",
      timezone: "UTC",
      status: "ACTIVE",
      visibility: "PUBLIC",
      createdAt: new Date(0).toISOString(),
      avatar: { kind: "DICEBEAR", style: "", seed: "", previewUrl: "" },
      interests: [],
    },
    preferences: {
      allow_dm: true,
      allow_mentions: true,
      allow_discovery: true,
      allow_behavior_tracking: false,
      allow_ai_features: false,
      allow_model_training: false,
      safety_filter_level: 1,
      notify_push: false,
      notify_email: false,
      digest_frequency: "OFF",
      version: 0,
    },
    blockedUsers: [],
    sessions: [],
  };
}
