import { DICEBEAR_STYLE, dicebearPreviewUrl } from "@/lib/dicebear";

import type {
  BlockCandidate,
  BlockedUser,
  DeletionRequestSample,
  ProfileDemoState,
  ProfileIdentity,
  ProfilePreferences,
  SessionAudit,
} from "./types";

export const PROFILE_DEMO_BANNER =
  "Preview updated — changes are not saved to your account.";

export const PROFILE_FIXTURE_IDENTITY: ProfileIdentity = {
  id: "usr_alex_morgan",
  displayName: "Alex Morgan",
  handle: "alexmorgan",
  bio: "Building things, exploring ideas, and finding good people to create with.",
  locale: "en",
  timezone: "Asia/Ho_Chi_Minh",
  status: "ACTIVE",
  visibility: "PUBLIC",
  createdAt: "2026-06-14T08:00:00Z",
  avatar: {
    kind: "DICEBEAR",
    style: DICEBEAR_STYLE,
    seed: "nexus",
    previewUrl: dicebearPreviewUrl("nexus"),
  },
  interests: ["tech", "gaming", "tech.ai", "design.photography"],
};

export const PROFILE_FIXTURE_PREFERENCES: ProfilePreferences = {
  allow_dm: true,
  allow_mentions: true,
  allow_discovery: true,
  allow_behavior_tracking: false,
  allow_ai_features: true,
  allow_model_training: false,
  safety_filter_level: 1,
  notify_push: true,
  notify_email: false,
  digest_frequency: "DAILY",
};

export const PROFILE_FIXTURE_BLOCKED: BlockedUser[] = [
  {
    id: "usr_blocked_jordan",
    displayName: "Jordan Hale",
    handle: "jordanhale",
    avatarUrl: dicebearPreviewUrl("ember"),
    blockedAt: "2026-09-02T14:20:00Z",
    expiresAt: null,
    reason_code: "USER_CHOICE",
  },
  {
    id: "usr_blocked_riley",
    displayName: "Riley Chen",
    handle: "rileychen",
    avatarUrl: dicebearPreviewUrl("flux"),
    blockedAt: "2026-08-18T09:05:00Z",
    expiresAt: "2026-12-01T00:00:00Z",
    reason_code: "SAFETY",
  },
];

/** Extra people for the demo “block someone” picker. */
export const PROFILE_BLOCK_CANDIDATES: BlockCandidate[] = [
  {
    id: "usr_cand_sam",
    displayName: "Sam Okonkwo",
    handle: "samoko",
    avatarUrl: dicebearPreviewUrl("harbor"),
  },
  {
    id: "usr_cand_mira",
    displayName: "Mira Soto",
    handle: "mirasoto",
    avatarUrl: dicebearPreviewUrl("willow"),
  },
  {
    id: "usr_cand_leo",
    displayName: "Leo Park",
    handle: "leopark",
    avatarUrl: dicebearPreviewUrl("glyph"),
  },
];

export const PROFILE_FIXTURE_SESSIONS: SessionAudit[] = [
  {
    id: "sess_current_win",
    deviceLabel: "Chrome on Windows",
    startedAt: "2026-10-20T08:12:00Z",
    lastActivityAt: "2026-10-25T08:40:00Z",
    status: "ACTIVE",
    isCurrent: true,
  },
  {
    id: "sess_iphone",
    deviceLabel: "Safari on iPhone",
    startedAt: "2026-10-18T19:30:00Z",
    lastActivityAt: "2026-10-24T22:10:00Z",
    status: "ACTIVE",
    isCurrent: false,
  },
  {
    id: "sess_mac_revoked",
    deviceLabel: "Chrome on Mac",
    startedAt: "2026-09-01T11:00:00Z",
    lastActivityAt: "2026-09-28T16:45:00Z",
    status: "REVOKED",
    isCurrent: false,
  },
];

export const PROFILE_FIXTURE_DELETION_HISTORY: DeletionRequestSample[] = [];

export function createProfileDemoBaseline(): ProfileDemoState {
  return {
    identity: structuredClone(PROFILE_FIXTURE_IDENTITY),
    preferences: structuredClone(PROFILE_FIXTURE_PREFERENCES),
    blockedUsers: structuredClone(PROFILE_FIXTURE_BLOCKED),
    sessions: structuredClone(PROFILE_FIXTURE_SESSIONS),
    deletionHistory: structuredClone(PROFILE_FIXTURE_DELETION_HISTORY),
  };
}

export const PROFILE_LOCALES = [
  { value: "en", label: "English" },
  { value: "vi", label: "Vietnamese" },
] as const;

export const PROFILE_TIMEZONES = [
  "Asia/Ho_Chi_Minh",
  "Asia/Bangkok",
  "Asia/Singapore",
  "Asia/Tokyo",
  "Europe/London",
  "Europe/Paris",
  "America/New_York",
  "America/Los_Angeles",
  "UTC",
] as const;

export const SAFETY_FILTER_LABELS: Record<0 | 1 | 2 | 3, string> = {
  0: "Off",
  1: "Standard",
  2: "Strict",
  3: "Maximum",
};
