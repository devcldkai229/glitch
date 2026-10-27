/**
 * CE04 admin fixtures — lifecycle, invites, ownership, audit.
 * Refresh resets via community-admin-store.
 */

import { COMMUNITY_WORLDS } from "./fixtures";
import type {
  AuditEvent,
  CommunityAdminBundle,
  CommunityAdminMeta,
  ManagedInvite,
  OwnershipTransfer,
} from "./types";

/** Owner member ids aligned with people-fixtures. */
export const OWNER_IDS: Record<string, string> = {
  "cw-signal-lab": "wm-owner-sl",
  "cw-orbit-ai": "wm-owner-oa",
  "cw-pixel-forge": "wm-owner-pf",
  "cw-type-atelier": "wm-owner-ta",
};

function metaFromWorld(communityId: string): CommunityAdminMeta | undefined {
  const w = COMMUNITY_WORLDS.find((c) => c.id === communityId);
  if (!w) return undefined;
  return {
    communityId: w.id,
    name: w.name,
    slug: w.slug,
    description: w.description,
    visibility: w.visibility,
    joinPolicy: w.joinPolicy,
    rules: [...w.rules],
    coverImage: w.coverImage,
    iconImage: w.iconImage,
    ownerUserId: OWNER_IDS[w.id] ?? `wm-owner-${w.id.slice(-4)}`,
    version: 1,
    lifecycleState: "ACTIVE",
  };
}

function seedAudit(communityId: string, actorLabel: string): AuditEvent[] {
  return [
    {
      id: `aud-${communityId}-1`,
      communityId,
      actorId: OWNER_IDS[communityId] ?? "wm-owner",
      actorLabel,
      action: "community.created",
      resourceType: "community",
      resourceId: communityId,
      summary: "Community created with default channels",
      createdAt: "2025-01-10T10:00:00.000Z",
    },
    {
      id: `aud-${communityId}-2`,
      communityId,
      actorId: OWNER_IDS[communityId] ?? "wm-owner",
      actorLabel,
      action: "role.created",
      resourceType: "role",
      resourceId: "role-mod",
      summary: "Created Moderator role",
      createdAt: "2025-03-01T12:00:00.000Z",
    },
  ];
}

function signalLabAdmin(): CommunityAdminBundle {
  const meta = metaFromWorld("cw-signal-lab")!;
  const invites: ManagedInvite[] = [
    {
      id: "inv-sl-1",
      communityId: "cw-signal-lab",
      codePrefix: "sigl",
      status: "ACTIVE",
      maxUses: 25,
      usesRemaining: 18,
      expiresAt: "2099-12-31T00:00:00.000Z",
      requireApproval: false,
      createdAt: "2026-09-01T10:00:00.000Z",
      creatorId: "wm-owner-sl",
    },
    {
      id: "inv-sl-2",
      communityId: "cw-signal-lab",
      codePrefix: "opsx",
      status: "REVOKED",
      maxUses: 5,
      usesRemaining: 3,
      expiresAt: null,
      requireApproval: true,
      createdAt: "2026-08-01T10:00:00.000Z",
      creatorId: "wm-iris",
    },
  ];
  return {
    meta,
    invites,
    redemptions: [
      {
        id: "red-sl-1",
        inviteId: "inv-sl-1",
        communityId: "cw-signal-lab",
        redeemerDisplayName: "Maya Ortiz",
        redeemerHandle: "maya",
        redeemedAt: "2026-09-15T14:00:00.000Z",
      },
    ],
    transfers: [],
    audit: seedAudit("cw-signal-lab", "Avery Stone"),
    revealedCodes: {},
  };
}

function orbitAdmin(): CommunityAdminBundle {
  const meta = metaFromWorld("cw-orbit-ai")!;
  return {
    meta,
    invites: [
      {
        id: "inv-oa-1",
        communityId: "cw-orbit-ai",
        codePrefix: "orbt",
        status: "ACTIVE",
        maxUses: 10,
        usesRemaining: 7,
        expiresAt: "2099-06-01T00:00:00.000Z",
        requireApproval: true,
        createdAt: "2026-10-01T08:00:00.000Z",
        creatorId: "wm-owner-oa",
      },
    ],
    redemptions: [],
    transfers: [] as OwnershipTransfer[],
    audit: seedAudit("cw-orbit-ai", "Dr. Quinn"),
    revealedCodes: {},
  };
}

function thinAdmin(communityId: string): CommunityAdminBundle | undefined {
  const meta = metaFromWorld(communityId);
  if (!meta) {
    const w = COMMUNITY_WORLDS.find((c) => c.id === communityId);
    if (!w) return undefined;
    return {
      meta: {
        communityId: w.id,
        name: w.name,
        slug: w.slug,
        description: w.description,
        visibility: w.visibility,
        joinPolicy: w.joinPolicy,
        rules: [...w.rules],
        coverImage: w.coverImage,
        ownerUserId: OWNER_IDS[w.id] ?? `wm-owner-${w.id.slice(-4)}`,
        version: 1,
        lifecycleState: "ACTIVE",
      },
      invites: [],
      redemptions: [],
      transfers: [],
      audit: seedAudit(w.id, "Owner"),
      revealedCodes: {},
    };
  }
  return {
    meta,
    invites: [],
    redemptions: [],
    transfers: [],
    audit: seedAudit(communityId, "Owner"),
    revealedCodes: {},
  };
}

export const ADMIN_BUNDLES: CommunityAdminBundle[] = [
  signalLabAdmin(),
  orbitAdmin(),
  ...COMMUNITY_WORLDS.filter(
    (w) => w.id !== "cw-signal-lab" && w.id !== "cw-orbit-ai",
  )
    .map((w) => thinAdmin(w.id))
    .filter((b): b is CommunityAdminBundle => Boolean(b)),
];

export function initialAdminBundle(
  communityId: string,
): CommunityAdminBundle | undefined {
  const found = ADMIN_BUNDLES.find((b) => b.meta.communityId === communityId);
  if (!found) return undefined;
  return {
    meta: { ...found.meta, rules: [...found.meta.rules] },
    invites: found.invites.map((i) => ({ ...i })),
    redemptions: found.redemptions.map((r) => ({ ...r })),
    transfers: found.transfers.map((t) => ({ ...t })),
    audit: found.audit.map((a) => ({ ...a })),
    revealedCodes: {},
  };
}

export function emptyAdminBundle(
  communityId: string,
  seed: {
    name: string;
    slug: string;
    description: string;
    coverImage: string;
    ownerUserId: string;
  },
): CommunityAdminBundle {
  return {
    meta: {
      communityId,
      name: seed.name,
      slug: seed.slug,
      description: seed.description,
      visibility: "PUBLIC",
      joinPolicy: "OPEN",
      rules: ["Be kind."],
      coverImage: seed.coverImage,
      ownerUserId: seed.ownerUserId,
      version: 1,
      lifecycleState: "ACTIVE",
    },
    invites: [],
    redemptions: [],
    transfers: [],
    audit: [],
    revealedCodes: {},
  };
}
