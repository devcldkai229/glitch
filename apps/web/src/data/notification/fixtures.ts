/**
 * Deterministic Notification Center fixtures.
 * Reuses Community world IDs (Signal Lab / Pixel Forge / Orbit AI / Type Atelier).
 */

import { COMMUNITY_WORLDS } from "@/data/community/fixtures";
import type {
  NotificationPreference,
  SampleNotification,
} from "@/data/notification/types";

export const NOTIF_DEMO_USER_ID = "persona-demo-01";

const NOW = new Date("2026-11-03T06:00:00.000Z");

function hoursAgo(h: number): string {
  return new Date(NOW.getTime() - h * 3600_000).toISOString();
}

function daysAgo(d: number): string {
  return new Date(NOW.getTime() - d * 86400_000).toISOString();
}

function hoursFromNow(h: number): string {
  return new Date(NOW.getTime() + h * 3600_000).toISOString();
}

export function notificationCommunityMeta(communityId: string) {
  const w = COMMUNITY_WORLDS.find((c) => c.id === communityId);
  return {
    id: communityId,
    name: w?.name ?? "Community",
    lettermark: w?.lettermark ?? "?",
    accent: w?.accent ?? "workshop",
    slug: w?.slug ?? communityId,
  };
}

export const INITIAL_NOTIFICATION_PREFERENCES: NotificationPreference[] = [
  {
    id: "pref-global",
    scopeType: "GLOBAL",
    communityId: null,
    channelId: null,
    muteUntil: null,
    mentionsOnly: false,
    deliverInApp: true,
    deliverEmail: false,
    quietHours: {
      start: "22:00",
      end: "07:00",
      timezone: "UTC",
    },
    digestMode: "DAILY",
    version: 1,
  },
  {
    id: "pref-pixel-forge",
    scopeType: "COMMUNITY",
    communityId: "cw-pixel-forge",
    channelId: null,
    muteUntil: hoursFromNow(20),
    mentionsOnly: true,
    deliverInApp: true,
    deliverEmail: false,
    quietHours: null,
    digestMode: "OFF",
    version: 1,
  },
  {
    id: "pref-sl-general",
    scopeType: "CHANNEL",
    communityId: "cw-signal-lab",
    channelId: "ch-sl-general",
    muteUntil: null,
    mentionsOnly: false,
    deliverInApp: true,
    deliverEmail: false,
    quietHours: null,
    digestMode: "INSTANT",
    version: 1,
  },
];

export function buildInitialNotifications(): SampleNotification[] {
  const actors = {
    maya: {
      id: "wm-maya",
      displayName: "Maya Ortiz",
      handle: "maya",
      lettermark: "M",
    },
    noah: {
      id: "wm-noah",
      displayName: "Noah Kim",
      handle: "noah",
      lettermark: "N",
    },
    iris: {
      id: "wm-iris",
      displayName: "Iris Park",
      handle: "iris",
      lettermark: "I",
    },
    sam: {
      id: "wm-sam",
      displayName: "Sam Rivera",
      handle: "sam",
      lettermark: "S",
    },
    avery: {
      id: "wm-avery",
      displayName: "Avery Stone",
      handle: "avery",
      lettermark: "A",
    },
  };

  const items: SampleNotification[] = [
    {
      id: "n-mention-1",
      type: "MENTION",
      communityId: "cw-signal-lab",
      channelId: "ch-sl-bip",
      actor: actors.maya,
      title: "Maya mentioned you in #build-in-public",
      bodyPreview:
        "@novachen the unread divider placement is chef's kiss — want a second pass?",
      createdAt: hoursAgo(1),
      readAt: null,
      state: "PENDING",
      expiresAt: null,
      target: {
        kind: "MESSAGE",
        access: "ALLOWED",
        communityId: "cw-signal-lab",
        channelId: "ch-sl-bip",
        channelName: "build-in-public",
        messageId: "msg-sl-bip-2",
        href: "/app/communities/signal-lab/channels/ch-sl-bip#msg-msg-sl-bip-2",
        previewTitle: "#build-in-public",
        previewBody:
          "@novachen the unread divider placement is chef's kiss — want a second pass?",
      },
    },
    {
      id: "n-reply-1",
      type: "REPLY",
      communityId: "cw-pixel-forge",
      channelId: "ch-pf-playtest",
      actor: actors.noah,
      title: "Noah replied to your message in #playtest",
      bodyPreview: "Ship the soft-lock tutorial — playtesters kept missing it.",
      createdAt: hoursAgo(3),
      readAt: null,
      state: "PENDING",
      expiresAt: null,
      target: {
        kind: "THREAD",
        access: "ALLOWED",
        communityId: "cw-pixel-forge",
        channelId: "ch-pf-playtest",
        channelName: "playtest",
        threadRootId: "msg-pf-root-1",
        previewTitle: "Tutorial soft-lock thread",
        previewBody: "Ship the soft-lock tutorial — playtesters kept missing it.",
      },
    },
    {
      id: "n-reply-thread",
      type: "REPLY",
      communityId: "cw-signal-lab",
      channelId: "ch-sl-announce",
      actor: null,
      title: "New replies in your discussion",
      bodyPreview: "4 new replies on Introducing Signal Lab Sessions",
      createdAt: hoursAgo(5),
      readAt: null,
      state: "PENDING",
      expiresAt: null,
      target: {
        kind: "THREAD",
        access: "ALLOWED",
        communityId: "cw-signal-lab",
        channelId: "ch-sl-announce",
        channelName: "announcements",
        threadRootId: "msg-sl-announce-1",
        previewTitle: "Introducing Signal Lab Sessions",
        previewBody: "Will Sessions be recorded for async folks?",
      },
    },
    {
      id: "n-invite-1",
      type: "INVITE",
      communityId: "cw-orbit-ai",
      channelId: null,
      actor: actors.avery,
      title: "Avery invited you to Orbit AI",
      bodyPreview: "Join researchers mapping evals and productized intelligence.",
      createdAt: hoursAgo(8),
      readAt: null,
      state: "PENDING",
      expiresAt: null,
      target: {
        kind: "INVITE",
        access: "ALLOWED",
        communityId: "cw-orbit-ai",
        href: "/app/communities/orbit-ai",
        previewTitle: "Orbit AI",
        previewBody: "Approval-required community invite (local preview).",
      },
    },
    {
      id: "n-system-join",
      type: "SYSTEM",
      communityId: "cw-type-atelier",
      channelId: null,
      actor: null,
      title: "Your join request was approved",
      bodyPreview: "Welcome to Type Atelier — start in #critique.",
      createdAt: hoursAgo(12),
      readAt: hoursAgo(10),
      state: "READ",
      expiresAt: null,
      featured: true,
      target: {
        kind: "COMMUNITY",
        access: "ALLOWED",
        communityId: "cw-type-atelier",
        href: "/app/communities/type-atelier",
        previewTitle: "Type Atelier",
        previewBody: "Membership is ACTIVE in this local preview.",
      },
    },
    {
      id: "n-system-transfer",
      type: "SYSTEM",
      communityId: "cw-signal-lab",
      channelId: null,
      actor: actors.iris,
      title: "Ownership transfer requested",
      bodyPreview: "Iris Park asked you to accept ownership of Signal Lab.",
      createdAt: daysAgo(1),
      readAt: null,
      state: "PENDING",
      expiresAt: null,
      featured: true,
      target: {
        kind: "SYSTEM",
        access: "ALLOWED",
        communityId: "cw-signal-lab",
        href: "/app/communities/signal-lab/settings",
        previewTitle: "Ownership transfer",
        previewBody:
          "Local preview only — Community Service ownership flow is not wired.",
      },
    },
    {
      id: "n-system-grace",
      type: "SYSTEM",
      communityId: "cw-signal-lab",
      channelId: null,
      actor: null,
      title: "Community Pro entering grace",
      bodyPreview:
        "Payment failed — Signal Lab capacity stays available during grace (preview).",
      createdAt: daysAgo(1),
      readAt: null,
      state: "PENDING",
      expiresAt: null,
      featured: true,
      target: {
        kind: "SYSTEM",
        access: "ALLOWED",
        communityId: "cw-signal-lab",
        href: "/app/communities/signal-lab/settings/membership",
        previewTitle: "Subscription grace",
        previewBody: "N2 entitlement warning — Membership Studio fixture only.",
      },
    },
    {
      id: "n-mention-read",
      type: "MENTION",
      communityId: "cw-orbit-ai",
      channelId: "ch-oa-general",
      actor: actors.sam,
      title: "Sam mentioned you in #general",
      bodyPreview: "@novachen sharing the eval harness notes from Friday.",
      createdAt: daysAgo(2),
      readAt: daysAgo(2),
      state: "READ",
      expiresAt: null,
      target: {
        kind: "MESSAGE",
        access: "ALLOWED",
        communityId: "cw-orbit-ai",
        channelId: "ch-oa-general",
        channelName: "general",
        previewTitle: "#general",
        previewBody: "@novachen sharing the eval harness notes from Friday.",
      },
    },
    {
      id: "n-restricted",
      type: "MENTION",
      communityId: "cw-vault-private",
      channelId: "ch-vault-ops",
      actor: actors.iris,
      title: "Iris mentioned you in a private channel",
      bodyPreview: "You no longer have access to this conversation.",
      createdAt: daysAgo(2),
      readAt: null,
      state: "PENDING",
      expiresAt: null,
      target: {
        kind: "MESSAGE",
        access: "RESTRICTED",
        communityId: "cw-vault-private",
        channelId: "ch-vault-ops",
        channelName: "ops",
        previewTitle: "Restricted",
        previewBody: "This conversation is no longer available to you.",
      },
    },
    {
      id: "n-deleted",
      type: "REPLY",
      communityId: "cw-signal-lab",
      channelId: "ch-sl-general",
      actor: actors.noah,
      title: "Noah replied to your message in #general",
      bodyPreview: "Original message was deleted.",
      createdAt: daysAgo(3),
      readAt: null,
      state: "PENDING",
      expiresAt: null,
      target: {
        kind: "MESSAGE",
        access: "DELETED",
        communityId: "cw-signal-lab",
        channelId: "ch-sl-general",
        channelName: "general",
        previewTitle: "Deleted message",
        previewBody: "The source message is no longer available.",
      },
    },
    {
      id: "n-expired",
      type: "INVITE",
      communityId: "cw-makers-loft",
      channelId: null,
      actor: actors.avery,
      title: "Invite expired",
      bodyPreview: "This invite link is past retention for the local preview.",
      createdAt: daysAgo(40),
      readAt: null,
      state: "PENDING",
      expiresAt: daysAgo(10),
      target: {
        kind: "INVITE",
        access: "EXPIRED",
        communityId: "cw-makers-loft",
        previewTitle: "Expired invite",
        previewBody: "Retention-expired notification (janitor N2 preview).",
      },
    },
  ];

  // Extra rows for scroll / pagination preview
  for (let i = 0; i < 12; i++) {
    items.push({
      id: `n-scroll-${i}`,
      type: i % 3 === 0 ? "MENTION" : "REPLY",
      communityId: "cw-signal-lab",
      channelId: "ch-sl-review",
      actor: i % 2 === 0 ? actors.maya : actors.sam,
      title:
        i % 3 === 0
          ? `Maya mentioned you in #code-review`
          : `Sam replied in #code-review`,
      bodyPreview: `Scroll fixture row ${i + 1} — local inbox only.`,
      createdAt: daysAgo(4 + Math.floor(i / 2)),
      readAt: i % 4 === 0 ? null : daysAgo(4),
      state: i % 4 === 0 ? "PENDING" : "READ",
      expiresAt: null,
      target: {
        kind: "MESSAGE",
        access: "ALLOWED",
        communityId: "cw-signal-lab",
        channelId: "ch-sl-review",
        channelName: "code-review",
        previewTitle: "#code-review",
        previewBody: `Scroll fixture row ${i + 1}`,
      },
    });
  }

  return items;
}

export function clonePreferences(): NotificationPreference[] {
  return structuredClone(INITIAL_NOTIFICATION_PREFERENCES);
}

export function cloneNotifications(): SampleNotification[] {
  return structuredClone(buildInitialNotifications());
}
