/**
 * Human-readable §6 permission catalog for CE03 UI.
 * Presentation only — not Community Service authority.
 */

import type { PermissionBit } from "../../data/community/types";

export type PermissionGroupId =
  | "GENERAL"
  | "MESSAGING"
  | "MODERATION"
  | "COMMUNITY"
  | "VOICE"
  | "OTHER";

export type PermissionMeta = {
  bit: PermissionBit;
  group: PermissionGroupId;
  label: string;
  description: string;
};

/** Labels/descriptions only — bit enum list lives in permissions.ts for node:test. */
export const PERMISSION_CATALOG: PermissionMeta[] = [
  {
    bit: "VIEW_CHANNEL",
    group: "GENERAL",
    label: "View channel",
    description: "See the channel in the tree and open its contents.",
  },
  {
    bit: "READ_HISTORY",
    group: "GENERAL",
    label: "Read history",
    description: "Read messages already posted in the channel.",
  },
  {
    bit: "SEND_MESSAGES",
    group: "MESSAGING",
    label: "Send messages",
    description: "Post in text channels.",
  },
  {
    bit: "SEND_IN_THREADS",
    group: "MESSAGING",
    label: "Send in threads",
    description: "Reply inside threads.",
  },
  {
    bit: "CREATE_THREADS",
    group: "MESSAGING",
    label: "Create threads",
    description: "Start new threads from messages.",
  },
  {
    bit: "ADD_REACTIONS",
    group: "MESSAGING",
    label: "Add reactions",
    description: "React to messages with emoji.",
  },
  {
    bit: "ATTACH_FILES",
    group: "MESSAGING",
    label: "Attach files",
    description: "Upload attachments with messages.",
  },
  {
    bit: "EMBED_LINKS",
    group: "MESSAGING",
    label: "Embed links",
    description: "Show rich link previews.",
  },
  {
    bit: "MENTION_EVERYONE",
    group: "MESSAGING",
    label: "Mention everyone",
    description: "Use @everyone / @here mentions.",
  },
  {
    bit: "MANAGE_MESSAGES",
    group: "MODERATION",
    label: "Manage messages",
    description: "Delete or pin others’ messages; announce.",
  },
  {
    bit: "MANAGE_THREADS",
    group: "MODERATION",
    label: "Manage threads",
    description: "Archive or delete threads you do not own.",
  },
  {
    bit: "MODERATE_MEMBERS",
    group: "MODERATION",
    label: "Timeout members",
    description: "Temporarily mute members (hierarchy applies).",
  },
  {
    bit: "KICK_MEMBERS",
    group: "MODERATION",
    label: "Kick members",
    description: "Remove a member; they may rejoin if policy allows.",
  },
  {
    bit: "BAN_MEMBERS",
    group: "MODERATION",
    label: "Ban members",
    description: "Ban a user from the community.",
  },
  {
    bit: "MANAGE_MEMBERS",
    group: "MODERATION",
    label: "Manage members",
    description: "Approve join requests and membership workflows.",
  },
  {
    bit: "CREATE_INVITE",
    group: "COMMUNITY",
    label: "Create invite",
    description: "Create invite links.",
  },
  {
    bit: "MANAGE_INVITES",
    group: "COMMUNITY",
    label: "Manage invites",
    description: "Revoke or audit invites.",
  },
  {
    bit: "CHANGE_NICKNAME",
    group: "COMMUNITY",
    label: "Change nickname",
    description: "Set your own community nickname.",
  },
  {
    bit: "MANAGE_NICKNAMES",
    group: "COMMUNITY",
    label: "Manage nicknames",
    description: "Change other members’ nicknames.",
  },
  {
    bit: "MANAGE_CHANNELS",
    group: "COMMUNITY",
    label: "Manage channels",
    description: "Create, edit, reorder, and archive channels.",
  },
  {
    bit: "MANAGE_ROLES",
    group: "COMMUNITY",
    label: "Manage roles",
    description: "Create and edit roles below your top priority.",
  },
  {
    bit: "MANAGE_COMMUNITY",
    group: "COMMUNITY",
    label: "Manage community",
    description: "Edit community settings and ownership-adjacent actions.",
  },
  {
    bit: "VIEW_AUDIT_LOG",
    group: "COMMUNITY",
    label: "View audit log",
    description: "Read the community audit trail.",
  },
  {
    bit: "CONNECT_VOICE",
    group: "VOICE",
    label: "Connect",
    description: "Join voice channels.",
  },
  {
    bit: "SPEAK",
    group: "VOICE",
    label: "Speak",
    description: "Talk in voice channels.",
  },
  {
    bit: "MUTE_MEMBERS",
    group: "VOICE",
    label: "Mute members",
    description: "Server-mute other people in voice channels.",
  },
  {
    bit: "DEAFEN_MEMBERS",
    group: "VOICE",
    label: "Deafen members",
    description: "Server-deafen other people in voice channels.",
  },
  {
    bit: "MOVE_MEMBERS",
    group: "VOICE",
    label: "Disconnect members",
    description: "Disconnect people from voice channels.",
  },
  {
    bit: "STREAM",
    group: "VOICE",
    label: "Camera",
    description: "Turn on the camera (live video) in voice channels.",
  },
  {
    bit: "SHARE_SCREEN",
    group: "VOICE",
    label: "Share screen",
    description: "Share a screen, window or tab (with its audio) in voice channels.",
  },
  {
    bit: "PUBLISH_GLINTS",
    group: "OTHER",
    label: "Publish Glints",
    description: "Publish Glints (posts, photos, short videos) in this community and its channels.",
  },
  {
    bit: "MANAGE_GLINTS",
    group: "OTHER",
    label: "Manage Glints",
    description: "Pin, feature or remove other people's Glints here.",
  },
  {
    bit: "START_LIVE",
    group: "OTHER",
    label: "Start live",
    description: "Start a live session in LIVE channels.",
  },
  {
    bit: "ADMINISTRATOR",
    group: "OTHER",
    label: "Administrator",
    description: "Bypasses channel permission checks (still respect owner rules).",
  },
];

export const PERMISSION_GROUPS: {
  id: PermissionGroupId;
  label: string;
}[] = [
  { id: "GENERAL", label: "General" },
  { id: "MESSAGING", label: "Messaging" },
  { id: "MODERATION", label: "Moderation" },
  { id: "COMMUNITY", label: "Community management" },
  { id: "VOICE", label: "Voice" },
  { id: "OTHER", label: "Other" },
];

export function metaForBit(bit: PermissionBit): PermissionMeta | undefined {
  return PERMISSION_CATALOG.find((p) => p.bit === bit);
}
