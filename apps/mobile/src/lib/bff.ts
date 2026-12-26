/**
 * Typed calls to the existing BFF routes (the same ones apps/web uses).
 * Wire types come from @glitch/client; shapes the web keeps in apps/web are
 * restated here as the narrow subset the phone reads.
 */
import type { HistoryWire, MessageWire, PinsWire, ProfilesWire, ThreadRepliesWire, ThreadWire } from "@glitch/client/messaging/wire";
import type { CategoryNode, ChannelNode } from "@glitch/client/community/types";
import { api } from "./api";

const enc = encodeURIComponent;

// --- App shell (GET /api/bff/shell) -------------------------------------
export type ShellCommunity = {
  id: string;
  slug: string;
  name: string;
  memberCount: number;
  iconObjectKey: string | null;
  mentions: number;
  channelMentions: Record<string, number>;
};
export type ShellMe = {
  id: string;
  handle: string;
  displayName: string;
  status: string;
  avatarSeed: string | null;
  onboardingCompleted: boolean;
};
export type ShellDto = {
  me: ShellMe | null;
  communities: ShellCommunity[] | null;
  notifications: { unread: number; capped: boolean } | null;
  plan: { code: string; name: string } | null;
  errors: Record<string, string>;
};
export const getShell = () => api<ShellDto>("GET", "/api/bff/shell");

// --- Community workspace (GET /api/community/workspaces/{id}) ------------
export type Workspace = {
  nav: { id: string; slug: string; name: string; description: string; memberCount: number; isMember: boolean };
  categories: CategoryNode[];
  channels: ChannelNode[];
};
export const getWorkspace = (id: string) => api<Workspace>("GET", `/api/community/workspaces/${enc(id)}`);

// --- Messaging (/api/messaging/*) ---------------------------------------
export type ReadStateWire = { channel_id: string; last_seq: number; last_read_seq: number; unread: number };
export type SendBody = {
  client_message_id: string;
  body: string;
  format?: "PLAIN" | "MARKDOWN";
  reply_to_id?: string | null;
  /** Completed uploads to attach (at most 10). */
  attachment_ids?: string[];
  /** A catalog sticker (never with attachments). */
  sticker_id?: string;
};
export type UploadIntentWire = { asset_id: string; upload_url: string; method: "PUT"; headers: Record<string, string | number>; expires_at: string };
export const REPORT_REASONS = ["SPAM", "HARASSMENT", "HATE", "SEXUAL", "VIOLENCE", "SELF_HARM", "MISINFORMATION", "OTHER"] as const;
export type ReportReason = (typeof REPORT_REASONS)[number];
type WithProfiles<T> = T & { profiles?: ProfilesWire };

const m = (path: string) => `/api/messaging/${path}`;
export const messaging = {
  history: (channelId: string, q: { before_seq?: number; after_seq?: number; limit?: number }) =>
    api<HistoryWire>("GET", m(`channels/${enc(channelId)}/messages`), { query: q }),
  send: (channelId: string, body: SendBody) =>
    api<WithProfiles<MessageWire>>("POST", m(`channels/${enc(channelId)}/messages`), { body }),
  edit: (channelId: string, messageId: string, body: string, version: number) =>
    api<WithProfiles<MessageWire>>("PATCH", m(`channels/${enc(channelId)}/messages/${enc(messageId)}`), {
      body: { body },
      ifMatch: version,
    }),
  remove: (channelId: string, messageId: string) =>
    api<WithProfiles<MessageWire>>("DELETE", m(`channels/${enc(channelId)}/messages/${enc(messageId)}`)),
  react: (channelId: string, messageId: string, emoji: string, add: boolean) =>
    api<void>(add ? "PUT" : "DELETE", m(`channels/${enc(channelId)}/messages/${enc(messageId)}/reactions/${enc(emoji)}/@me`)),
  markRead: (channelId: string, seq: number) => api<void>("PUT", m(`channels/${enc(channelId)}/read`), { body: { seq } }),
  readStates: (channelIds: string[]) =>
    api<{ items: ReadStateWire[] }>("POST", m("read-states/query"), { body: { channel_ids: channelIds.slice(0, 100) } }),
  typing: (channelId: string) => api<void>("POST", m(`channels/${enc(channelId)}/typing`)),
  createThread: (channelId: string, rootMessageId: string) =>
    api<WithProfiles<ThreadWire>>("POST", m(`channels/${enc(channelId)}/messages/${enc(rootMessageId)}/thread`), { body: {} }),
  threadReplies: (threadId: string, afterSeq = 0) =>
    api<ThreadRepliesWire>("GET", m(`threads/${enc(threadId)}/messages`), { query: { after_seq: afterSeq, limit: 100 } }),
  replyInThread: (threadId: string, body: SendBody) =>
    api<WithProfiles<MessageWire>>("POST", m(`threads/${enc(threadId)}/messages`), { body }),
  pin: (channelId: string, messageId: string, pinned: boolean) =>
    api<void>(pinned ? "PUT" : "DELETE", m(`channels/${enc(channelId)}/pins/${enc(messageId)}`)),
  pins: (channelId: string) => api<PinsWire>("GET", m(`channels/${enc(channelId)}/pins`)),
  report: (channelId: string, messageId: string, reason: ReportReason) =>
    api<{ id: string; already_reported?: boolean }>("POST", m(`channels/${enc(channelId)}/messages/${enc(messageId)}/reports`), {
      body: { reason },
    }),
  /** The author of a message hidden by moderation asks for a second look. */
  appeal: (channelId: string, messageId: string) =>
    api<void>("POST", m(`channels/${enc(channelId)}/messages/${enc(messageId)}/appeal`), { body: {} }),
  uploadIntent: (channelId: string, file: { name: string; type: string; size: number }) =>
    api<UploadIntentWire>("POST", m(`channels/${enc(channelId)}/uploads`), {
      body: { filename: file.name, content_type: file.type, size: file.size },
    }),
  completeUpload: (assetId: string) => api<void>("POST", m(`uploads/${enc(assetId)}/complete`)),
  attachmentUrl: (assetId: string) => api<{ url: string; expires_at: string }>("GET", m(`attachments/${enc(assetId)}/url`)),
};

// --- Direct messages (GL-ADR-031; the DM id is its channel id) -----------
export type DMProfile = { displayName: string; handle: string; avatarSeed?: string | null };
export type DMWire = {
  id: string;
  peer_user_id: string;
  last_seq: number;
  last_read_seq: number;
  unread: number;
  last_message?: { id: string; author_id?: string; body?: string; sticker_name?: string; has_files?: boolean; deleted?: boolean; at: string };
  created_at: string;
};
export type DMPage = { items: DMWire[]; next_cursor?: string; profiles?: Record<string, DMProfile> };
export const dms = {
  list: (cursor?: string) => api<DMPage>("GET", m("dms"), { query: { cursor, limit: 30 } }),
  unread: () => api<{ conversations: number }>("GET", m("dms/unread")),
};

// --- Notifications ------------------------------------------------------
export type NotificationItem = {
  id: string;
  type: string;
  community_id: string | null;
  channel_id: string | null;
  actor_user_id: string | null;
  thread_id: string | null;
  title: string | null;
  body_preview: string | null;
  read: boolean;
  created_at: string;
};
export type NotificationPage = { items: NotificationItem[]; next_cursor: string | null; profiles?: ProfilesWire };
export type NotificationTarget = {
  community_id: string | null;
  channel_id: string | null;
  message_id: string | null;
  seq: number | null;
  thread_id: string | null;
};
const n = (path: string) => `/api/gw/notification/v1/${path}`;
export const notifications = {
  list: (cursor?: string) =>
    api<NotificationPage>("GET", "/api/bff/notifications", { query: { filter: "all", cursor, limit: 30 } }),
  target: (id: string) => api<NotificationTarget>("GET", n(`notifications/${enc(id)}/target`)),
  markRead: (id: string) => api<void>("POST", n(`notifications/${enc(id)}/read`)),
};

// --- Push devices (contracts/notification-push.md) -------------------------
export type PushDevice = { id: string; platform: string; device_label: string; locale: string };
export const pushDevices = {
  register: (token: string, label: string, locale: string) =>
    api<PushDevice>("PUT", n("push-devices"), { body: { token, platform: "android", device_label: label, locale } }),
  remove: (id: string) => api<void>("DELETE", n(`push-devices/${enc(id)}`)),
};

// --- Realtime (POST /api/realtime/ticket) ---------------------------------
export const realtimeTicket = () => api<{ ticket: string; wsUrl: string | null }>("POST", "/api/realtime/ticket");

// --- Live (GET /api/bff/live/communities/{id}/broadcasts/live) -------------
export type LiveBroadcast = { id: string; host_user_id: string; community_id: string; channel_id: string; title: string; state: string };
export const liveBroadcasts = (communityId: string) =>
  api<{ items: LiveBroadcast[] }>("GET", `/api/bff/live/communities/${enc(communityId)}/broadcasts/live`);
