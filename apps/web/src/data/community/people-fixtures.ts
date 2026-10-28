/**
 * CE03 people / roles / bans / overrides / join requests.
 * Tied to CE01 community ids. Refresh resets via community-people-store.
 */

import type {
  BanRecord,
  ChannelOverride,
  CommunityPeopleBundle,
  CommunityRole,
  JoinRequest,
  MemberRecord,
  PermissionBit,
} from "./types";

const EVERYONE_BITS: PermissionBit[] = [
  "VIEW_CHANNEL",
  "READ_HISTORY",
  "SEND_MESSAGES",
  "SEND_IN_THREADS",
  "CREATE_THREADS",
  "ADD_REACTIONS",
  "ATTACH_FILES",
  "EMBED_LINKS",
  "CREATE_INVITE",
  "CHANGE_NICKNAME",
];

const MOD_BITS: PermissionBit[] = [
  ...EVERYONE_BITS,
  "MANAGE_MESSAGES",
  "MANAGE_THREADS",
  "MODERATE_MEMBERS",
  "KICK_MEMBERS",
  "MANAGE_NICKNAMES",
  "MANAGE_CHANNELS",
  "MENTION_EVERYONE",
];

function role(
  communityId: string,
  partial: Omit<CommunityRole, "communityId" | "version" | "denyBits"> & {
    version?: number;
    denyBits?: PermissionBit[];
  },
): CommunityRole {
  const { denyBits, version, ...rest } = partial;
  return {
    communityId,
    version: version ?? 1,
    denyBits: denyBits ?? [],
    ...rest,
  };
}

function member(
  communityId: string,
  partial: Omit<MemberRecord, "communityId">,
): MemberRecord {
  return { communityId, ...partial };
}

function signalLab(): CommunityPeopleBundle {
  const cid = "cw-signal-lab";
  const roles: CommunityRole[] = [
    role(cid, {
      id: "role-sl-everyone",
      name: "@everyone",
      color: "#94a3b8",
      priority: 0,
      isDefault: true,
      isManaged: true,
      allowBits: EVERYONE_BITS,
      memberCountApprox: 1284,
    }),
    role(cid, {
      id: "role-sl-mod",
      name: "Moderator",
      color: "#38bdf8",
      priority: 50,
      isDefault: false,
      isManaged: false,
      allowBits: MOD_BITS,
      memberCountApprox: 4,
    }),
    role(cid, {
      id: "role-sl-builder",
      name: "Builder",
      color: "#a3e635",
      priority: 20,
      isDefault: false,
      isManaged: false,
      allowBits: [...EVERYONE_BITS, "MENTION_EVERYONE"],
      memberCountApprox: 42,
    }),
  ];
  const members: MemberRecord[] = [
    member(cid, {
      id: "wm-owner-sl",
      displayName: "Avery Stone",
      handle: "avery",
      nickname: "Lab Lead",
      lettermark: "A",
      joinedAt: "2025-01-10T10:00:00.000Z",
      status: "ACTIVE",
      roleIds: ["role-sl-everyone", "role-sl-mod", "role-sl-builder"],
      mutedUntil: null,
      isOwner: true,
    }),
    member(cid, {
      id: "wm-iris",
      displayName: "Iris Park",
      handle: "iris",
      nickname: null,
      lettermark: "I",
      joinedAt: "2025-03-02T12:00:00.000Z",
      status: "ACTIVE",
      roleIds: ["role-sl-everyone", "role-sl-mod"],
      mutedUntil: null,
      isOwner: false,
    }),
    member(cid, {
      id: "wm-maya",
      displayName: "Maya Ortiz",
      handle: "maya",
      nickname: "maya.build",
      lettermark: "M",
      joinedAt: "2025-06-18T09:30:00.000Z",
      status: "ACTIVE",
      roleIds: ["role-sl-everyone", "role-sl-builder"],
      mutedUntil: null,
      isOwner: false,
    }),
    member(cid, {
      id: "wm-noah",
      displayName: "Noah Kim",
      handle: "noah",
      nickname: null,
      lettermark: "K",
      joinedAt: "2025-08-01T16:00:00.000Z",
      status: "ACTIVE",
      roleIds: ["role-sl-everyone"],
      mutedUntil: null,
      isOwner: false,
    }),
    member(cid, {
      id: "wm-sam",
      displayName: "Sam Rivera",
      handle: "sam",
      nickname: null,
      lettermark: "S",
      joinedAt: "2025-09-12T11:00:00.000Z",
      status: "ACTIVE",
      roleIds: ["role-sl-everyone", "role-sl-builder"],
      mutedUntil: "2099-01-01T00:00:00.000Z",
      isOwner: false,
    }),
    member(cid, {
      id: "wm-left-sl",
      displayName: "Jordan Lee",
      handle: "jordan",
      nickname: null,
      lettermark: "J",
      joinedAt: "2025-02-01T08:00:00.000Z",
      status: "LEFT",
      roleIds: [],
      mutedUntil: null,
      isOwner: false,
    }),
  ];
  const bans: BanRecord[] = [
    {
      id: "ban-sl-1",
      communityId: cid,
      userId: "wm-banned-sl",
      displayName: "Spam Bot",
      handle: "spambot",
      status: "ACTIVE",
      reason: "Automated spam in #general",
      createdAt: "2026-09-01T12:00:00.000Z",
      expiresAt: null,
    },
    {
      id: "ban-sl-2",
      communityId: cid,
      userId: "wm-exban-sl",
      displayName: "Riley Chen",
      handle: "riley",
      status: "REVOKED",
      reason: "Temp dispute — later unbanned",
      createdAt: "2026-05-01T12:00:00.000Z",
      expiresAt: null,
    },
  ];
  const overrides: ChannelOverride[] = [
    {
      id: "ov-sl-1",
      communityId: cid,
      channelId: "ch-sl-ops",
      principalType: "ROLE",
      principalId: "role-sl-mod",
      bits: { VIEW_CHANNEL: "ALLOW", SEND_MESSAGES: "ALLOW" },
    },
    {
      id: "ov-sl-2",
      communityId: cid,
      channelId: "ch-sl-announce",
      principalType: "ROLE",
      principalId: "role-sl-everyone",
      bits: { SEND_MESSAGES: "DENY" },
    },
  ];
  return {
    communityId: cid,
    roles,
    members,
    joinRequests: [],
    bans,
    overrides,
  };
}

function orbitAi(): CommunityPeopleBundle {
  const cid = "cw-orbit-ai";
  const roles: CommunityRole[] = [
    role(cid, {
      id: "role-oa-everyone",
      name: "@everyone",
      color: "#94a3b8",
      priority: 0,
      isDefault: true,
      isManaged: true,
      allowBits: EVERYONE_BITS,
      memberCountApprox: 2103,
    }),
    role(cid, {
      id: "role-oa-mod",
      name: "Moderator",
      color: "#c084fc",
      priority: 40,
      isDefault: false,
      isManaged: false,
      allowBits: [...MOD_BITS, "MANAGE_MEMBERS", "BAN_MEMBERS"],
      memberCountApprox: 6,
    }),
  ];
  const members: MemberRecord[] = [
    member(cid, {
      id: "wm-owner-oa",
      displayName: "Dr. Quinn",
      handle: "quinn",
      nickname: null,
      lettermark: "Q",
      joinedAt: "2024-11-01T00:00:00.000Z",
      status: "ACTIVE",
      roleIds: ["role-oa-everyone", "role-oa-mod"],
      mutedUntil: null,
      isOwner: true,
    }),
    member(cid, {
      id: "wm-iris",
      displayName: "Iris Park",
      handle: "iris",
      nickname: null,
      lettermark: "I",
      joinedAt: "2025-01-15T00:00:00.000Z",
      status: "ACTIVE",
      roleIds: ["role-oa-everyone", "role-oa-mod"],
      mutedUntil: null,
      isOwner: false,
    }),
  ];
  const joinRequests: JoinRequest[] = [
    {
      id: "jr-oa-1",
      communityId: cid,
      displayName: "Casey Ng",
      handle: "casey",
      lettermark: "C",
      submittedAt: "2026-10-25T08:00:00.000Z",
      status: "PENDING",
    },
    {
      id: "jr-oa-2",
      communityId: cid,
      displayName: "Taylor Brooks",
      handle: "taylor",
      lettermark: "T",
      submittedAt: "2026-10-26T14:20:00.000Z",
      status: "PENDING",
    },
  ];
  return {
    communityId: cid,
    roles,
    members,
    joinRequests,
    bans: [],
    overrides: [],
  };
}

function thinPeople(
  communityId: string,
  rolePrefix: string,
): CommunityPeopleBundle {
  const everyoneId = `role-${rolePrefix}-everyone`;
  return {
    communityId,
    roles: [
      role(communityId, {
        id: everyoneId,
        name: "@everyone",
        color: "#94a3b8",
        priority: 0,
        isDefault: true,
        isManaged: true,
        allowBits: EVERYONE_BITS,
        memberCountApprox: 100,
      }),
    ],
    members: [
      member(communityId, {
        id: `wm-owner-${rolePrefix}`,
        displayName: "Owner",
        handle: "owner",
        nickname: null,
        lettermark: "O",
        joinedAt: "2025-01-01T00:00:00.000Z",
        status: "ACTIVE",
        roleIds: [everyoneId],
        mutedUntil: null,
        isOwner: true,
      }),
      member(communityId, {
        id: "wm-maya",
        displayName: "Maya Ortiz",
        handle: "maya",
        nickname: null,
        lettermark: "M",
        joinedAt: "2025-06-01T00:00:00.000Z",
        status: "ACTIVE",
        roleIds: [everyoneId],
        mutedUntil: null,
        isOwner: false,
      }),
    ],
    joinRequests: [],
    bans: [],
    overrides: [],
  };
}

export const PEOPLE_BUNDLES: CommunityPeopleBundle[] = [
  signalLab(),
  orbitAi(),
  thinPeople("cw-pixel-forge", "pf"),
  thinPeople("cw-type-atelier", "ta"),
  thinPeople("cw-night-radio", "nr"),
  thinPeople("cw-particle-club", "pc"),
  thinPeople("cw-makers-loft", "ml"),
  thinPeople("cw-vault-private", "vp"),
  thinPeople("cw-invite-garden", "ig"),
  thinPeople("cw-full-house", "fh"),
  thinPeople("cw-banned-outpost", "eo"),
];

export function initialPeopleBundle(
  communityId: string,
): CommunityPeopleBundle | undefined {
  const found = PEOPLE_BUNDLES.find((b) => b.communityId === communityId);
  if (!found) return undefined;
  return {
    communityId: found.communityId,
    roles: found.roles.map((r) => ({
      ...r,
      allowBits: [...r.allowBits],
      denyBits: [...r.denyBits],
    })),
    members: found.members.map((m) => ({ ...m, roleIds: [...m.roleIds] })),
    joinRequests: found.joinRequests.map((j) => ({ ...j })),
    bans: found.bans.map((b) => ({ ...b })),
    overrides: found.overrides.map((o) => ({ ...o, bits: { ...o.bits } })),
  };
}

export function emptyPeopleBundle(communityId: string): CommunityPeopleBundle {
  return thinPeople(communityId, communityId.slice(-4));
}
