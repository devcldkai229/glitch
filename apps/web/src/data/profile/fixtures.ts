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

/** Deterministic UUIDs for mock Identity (createBlock requires UUID). */
export const PROFILE_FIXTURE_IDS = {
  self: "01900000-0000-7000-8000-000000000001",
  jordan: "01900000-0000-7000-8000-000000000002",
  riley: "01900000-0000-7000-8000-000000000003",
  sam: "01900000-0000-7000-8000-000000000004",
  mira: "01900000-0000-7000-8000-000000000005",
  leo: "01900000-0000-7000-8000-000000000006",
  blockJordan: "01900000-0000-7000-8000-0000000000a1",
  blockRiley: "01900000-0000-7000-8000-0000000000a2",
  sessCurrent: "01900000-0000-7000-8000-0000000000b1",
  sessIphone: "01900000-0000-7000-8000-0000000000b2",
  sessMac: "01900000-0000-7000-8000-0000000000b3",
} as const;

export const PROFILE_FIXTURE_IDENTITY: ProfileIdentity = {
  id: PROFILE_FIXTURE_IDS.self,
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
  version: 1,
};

export const PROFILE_FIXTURE_BLOCKED: BlockedUser[] = [
  {
    id: PROFILE_FIXTURE_IDS.jordan,
    displayName: "Jordan Hale",
    handle: "jordanhale",
    avatarUrl: dicebearPreviewUrl("ember"),
    blockedAt: "2026-09-02T14:20:00Z",
    expiresAt: null,
    reason_code: "USER_CHOICE",
  },
  {
    id: PROFILE_FIXTURE_IDS.riley,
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
    id: PROFILE_FIXTURE_IDS.sam,
    displayName: "Sam Okonkwo",
    handle: "samoko",
    avatarUrl: dicebearPreviewUrl("harbor"),
  },
  {
    id: PROFILE_FIXTURE_IDS.mira,
    displayName: "Mira Soto",
    handle: "mirasoto",
    avatarUrl: dicebearPreviewUrl("willow"),
  },
  {
    id: PROFILE_FIXTURE_IDS.leo,
    displayName: "Leo Park",
    handle: "leopark",
    avatarUrl: dicebearPreviewUrl("glyph"),
  },
];

export const PROFILE_FIXTURE_SESSIONS: SessionAudit[] = [
  {
    id: PROFILE_FIXTURE_IDS.sessCurrent,
    deviceLabel: "Chrome on Windows",
    startedAt: "2026-10-20T08:12:00Z",
    lastActivityAt: "2026-10-25T08:40:00Z",
    status: "ACTIVE",
    isCurrent: true,
  },
  {
    id: PROFILE_FIXTURE_IDS.sessIphone,
    deviceLabel: "Safari on iPhone",
    startedAt: "2026-10-18T19:30:00Z",
    lastActivityAt: "2026-10-24T22:10:00Z",
    status: "ACTIVE",
    isCurrent: false,
  },
  {
    id: PROFILE_FIXTURE_IDS.sessMac,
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
