/**
 * Permission groups shown in the role and channel-override editors, same
 * order and grouping as the web (lib/community/permission-catalog.ts).
 * Labels live in the i18n `permissions` section. Presentation only:
 * Community decides what each bit allows.
 */
import type { PermissionBit } from "@glitch/client/community/types";

export type PermissionGroup = { id: string; bits: PermissionBit[] };

export const PERMISSION_GROUPS: PermissionGroup[] = [
  { id: "GENERAL", bits: ["VIEW_CHANNEL", "READ_HISTORY"] },
  { id: "MESSAGING", bits: ["SEND_MESSAGES", "SEND_IN_THREADS", "CREATE_THREADS", "ADD_REACTIONS", "ATTACH_FILES", "EMBED_LINKS", "MENTION_EVERYONE"] },
  { id: "MODERATION", bits: ["MANAGE_MESSAGES", "MANAGE_THREADS", "MODERATE_MEMBERS", "KICK_MEMBERS", "BAN_MEMBERS", "MANAGE_MEMBERS"] },
  { id: "COMMUNITY", bits: ["CREATE_INVITE", "MANAGE_INVITES", "CHANGE_NICKNAME", "MANAGE_NICKNAMES", "MANAGE_CHANNELS", "MANAGE_ROLES", "MANAGE_COMMUNITY", "VIEW_AUDIT_LOG"] },
  { id: "VOICE", bits: ["CONNECT_VOICE", "SPEAK", "MUTE_MEMBERS", "DEAFEN_MEMBERS", "MOVE_MEMBERS", "STREAM", "SHARE_SCREEN"] },
  { id: "OTHER", bits: ["PUBLISH_GLINTS", "MANAGE_GLINTS", "START_LIVE", "ADMINISTRATOR"] },
];
