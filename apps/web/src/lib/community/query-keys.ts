/** TanStack Query keys for Community Phase 1–2c. */

export const communityQueryKeys = {
  all: ["community"] as const,
  discover: (cursor?: string) =>
    ["community", "discover", cursor ?? ""] as const,
  workspace: (idOrSlug: string) =>
    ["community", "workspace", idOrSlug] as const,
  members: (idOrSlug: string) => ["community", "members", idOrSlug] as const,
  roles: (communityId: string) => ["community", "roles", communityId] as const,
  roleMembers: (communityId: string, roleId: string) =>
    ["community", "role-members", communityId, roleId] as const,
  bans: (communityId: string) => ["community", "bans", communityId] as const,
  joinRequests: (communityId: string) =>
    ["community", "join-requests", communityId] as const,
  invites: (communityId: string) =>
    ["community", "invites", communityId] as const,
  redemptions: (communityId: string, inviteId: string) =>
    ["community", "redemptions", communityId, inviteId] as const,
  overrides: (channelId: string) =>
    ["community", "overrides", channelId] as const,
  preview: (idOrSlug: string) =>
    ["community", "preview", idOrSlug] as const,
  ownership: (communityId: string) =>
    ["community", "ownership", communityId] as const,
  audit: (communityId: string) => ["community", "audit", communityId] as const,
};
