/**
 * Frontend demo types aligned with Identity domain enums / field names.
 * Local sample data only — not wired to Identity APIs.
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
  avatarUrl: string;
  blockedAt: string;
  expiresAt: string | null;
  reason_code: BlockReason;
};

/** Directory of people available to block in the demo (not yet blocked). */
export type BlockCandidate = {
  id: string;
  displayName: string;
  handle: string;
  avatarUrl: string;
};

export type SessionAudit = {
  id: string;
  deviceLabel: string;
  startedAt: string;
  lastActivityAt: string;
  status: SessionStatus;
  isCurrent: boolean;
};

export type DeletionRequestSample = {
  id: string;
  state: DeletionState;
  requestedAt: string;
  scheduledFor: string | null;
};

export type ProfileDemoState = {
  identity: ProfileIdentity;
  preferences: ProfilePreferences;
  blockedUsers: BlockedUser[];
  sessions: SessionAudit[];
  deletionHistory: DeletionRequestSample[];
};
