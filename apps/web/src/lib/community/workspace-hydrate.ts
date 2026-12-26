/**
 * Shared shape for BFF workspace hydrate + client hook.
 */

import type {
  CategoryNode,
  ChannelNode,
  CommunityVisibility,
  JoinPolicy,
  PermissionBit,
} from "@/data/community/types";
import type { ProfileRef } from "@/lib/community/mappers";

export type WorkspaceHydrateNav = {
  id: string;
  slug: string;
  name: string;
  description: string;
  visibility: CommunityVisibility;
  joinPolicy: JoinPolicy;
  memberCount: number;
  memberLimit: number | null;
  ownerUserId: string;
  version: number;
  state: string;
  isMember: boolean;
  isOwner: boolean;
  lettermark: string;
  /** settings.topic_keys, primary first. */
  topicKeys: string[];
};

export type WorkspaceHydrateResponse = {
  nav: WorkspaceHydrateNav;
  permissions: PermissionBit[];
  categories: CategoryNode[];
  channels: ChannelNode[];
  ownerProfile: ProfileRef | null;
};

export type WorkspaceMembersResponse = {
  communityId: string;
  items: Array<{
    id: string;
    displayName: string;
    handle: string;
    lettermark: string;
    avatarSeed: string | null;
    nickname: string | null;
    joinedAt: string;
    roleIds: string[];
    mutedUntil: string | null;
    isOwner: boolean;
    status: "ACTIVE";
  }>;
  nextCursor: string | null;
};
