/**
 * Browser client for the Messaging BFF (`/api/messaging/*`). Same-origin
 * cookie session; the BFF attaches the access token server-side.
 */

import { MessagingError } from "./errors";
import { renewSession } from "@/lib/bff/renew-session";
import type {
  HistoryWire,
  MessageWire,
  PinsWire,
  ProfilesWire,
  ReactorsWire,
  RevisionsWire,
  ThreadRepliesWire,
  ThreadStateWire,
  ThreadWire,
} from "./wire";

type WithProfiles<T> = T & { profiles?: ProfilesWire };

async function call<T>(
  method: string,
  path: string,
  opts?: { body?: unknown; ifMatch?: number; query?: Record<string, string | number | undefined> },
): Promise<T> {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(opts?.query ?? {})) {
    if (v !== undefined && v !== "") qs.set(k, String(v));
  }
  const url = `/api/messaging/${path}${qs.size ? `?${qs}` : ""}`;
  const headers: Record<string, string> = { Accept: "application/json" };
  if (opts?.body !== undefined) headers["Content-Type"] = "application/json";
  if (opts?.ifMatch !== undefined) headers["If-Match"] = `"${opts.ifMatch}"`;
  const send = () =>
    fetch(url, {
      method,
      headers,
      body: opts?.body === undefined ? undefined : JSON.stringify(opts.body),
      credentials: "same-origin",
      cache: "no-store",
    });
  let res: Response;
  try {
    res = await send();
    // An expired access token: renew the session cookie once, then retry.
    if (res.status === 401 && (await renewSession())) res = await send();
  } catch {
    throw new MessagingError(0, "network_error", "Network error");
  }
  if (res.status === 204) return undefined as T;
  let data: unknown = null;
  try {
    data = await res.json();
  } catch {
    /* empty body */
  }
  if (!res.ok) {
    const e = (data ?? {}) as { error?: string; message?: string } & Record<string, unknown>;
    throw new MessagingError(res.status, e.error ?? "http_error", e.message ?? res.statusText, e);
  }
  return data as T;
}

/** Shared with sibling client modules (stickers) so every call keeps one error shape. */
export const messagingCall = call;

const enc = encodeURIComponent;

export type SendBody = {
  client_message_id: string;
  body: string;
  format?: "PLAIN" | "MARKDOWN";
  reply_to_id?: string | null;
  /** Completed uploads (#23/#24) to attach, at most 10. */
  attachment_ids?: string[];
  /** A catalog sticker (never with attachments). */
  sticker_id?: string;
};

export type UploadIntentWire = {
  asset_id: string;
  upload_url: string;
  method: "PUT";
  headers: { "Content-Type": string; "Content-Length": number };
  expires_at: string;
};

export const REPORT_REASONS = ["SPAM", "HARASSMENT", "HATE", "SEXUAL", "VIOLENCE", "SELF_HARM", "MISINFORMATION", "OTHER"] as const;
export type ReportReason = (typeof REPORT_REASONS)[number];
export type ReportState = "OPEN" | "ACTIONED" | "DISMISSED";

export type ReportWire = {
  id: string;
  community_id: string;
  channel_id: string;
  message_id: string;
  reason: ReportReason;
  note: string | null;
  state: ReportState;
  created_at: string;
  resolved_at?: string;
  resolved_by?: string;
  /** True when the caller had reported this message before (nothing changed). */
  already_reported?: boolean;
};

export type ReportQueueItemWire = Omit<ReportWire, "note"> & {
  latest_note: string | null;
  reports: number;
  reasons: ReportReason[];
  message?: MessageWire;
  /** Filed by AI moderation (GL-ADR-070); members' reports have none. */
  ai?: { category: string; confidence: number | null; appeal_note: string | null; appealed_at: string | null } | null;
};

export type ReportQueueWire = { items: ReportQueueItemWire[]; next_cursor: string | null; profiles?: ProfilesWire };

export type ReadStateWire = {
  channel_id: string;
  last_seq: number;
  last_read_seq: number;
  unread: number;
  last_activity_at: string | null;
};

export const messagingApi = {
  history: (channelId: string, q: { before_seq?: number; after_seq?: number; around_seq?: number; limit?: number }) =>
    call<HistoryWire>("GET", `channels/${enc(channelId)}/messages`, { query: q }),
  send: (channelId: string, body: SendBody) =>
    call<WithProfiles<MessageWire>>("POST", `channels/${enc(channelId)}/messages`, { body }),
  edit: (channelId: string, messageId: string, body: string, version: number) =>
    call<WithProfiles<MessageWire>>("PATCH", `channels/${enc(channelId)}/messages/${enc(messageId)}`, {
      body: { body },
      ifMatch: version,
    }),
  remove: (channelId: string, messageId: string) =>
    call<WithProfiles<MessageWire>>("DELETE", `channels/${enc(channelId)}/messages/${enc(messageId)}`),
  react: (channelId: string, messageId: string, emoji: string, add: boolean) =>
    call<void>(add ? "PUT" : "DELETE", `channels/${enc(channelId)}/messages/${enc(messageId)}/reactions/${enc(emoji)}/@me`),
  reactors: (channelId: string, messageId: string, emoji: string, cursor?: string) =>
    call<ReactorsWire>("GET", `channels/${enc(channelId)}/messages/${enc(messageId)}/reactions/${enc(emoji)}`, {
      query: { cursor, limit: 50 },
    }),
  revisions: (channelId: string, messageId: string) =>
    call<RevisionsWire>("GET", `channels/${enc(channelId)}/messages/${enc(messageId)}/revisions`, { query: { limit: 50 } }),
  createThread: (channelId: string, rootMessageId: string, name?: string) =>
    call<WithProfiles<ThreadWire>>("POST", `channels/${enc(channelId)}/messages/${enc(rootMessageId)}/thread`, {
      body: name ? { name } : {},
    }),
  threadReplies: (threadId: string, afterSeq = 0) =>
    call<ThreadRepliesWire>("GET", `threads/${enc(threadId)}/messages`, { query: { after_seq: afterSeq, limit: 100 } }),
  replyInThread: (threadId: string, body: SendBody) =>
    call<WithProfiles<MessageWire>>("POST", `threads/${enc(threadId)}/messages`, { body }),
  updateThread: (threadId: string, version: number, patch: { name?: string; state?: ThreadStateWire }) =>
    call<WithProfiles<ThreadWire>>("PATCH", `threads/${enc(threadId)}`, { body: patch, ifMatch: version }),
  pin: (channelId: string, messageId: string, pinned: boolean) =>
    call<void>(pinned ? "PUT" : "DELETE", `channels/${enc(channelId)}/pins/${enc(messageId)}`),
  pins: (channelId: string) => call<PinsWire>("GET", `channels/${enc(channelId)}/pins`),
  /** Report a message to the channel's moderators (GL-ADR-056): 201 new, 200 already reported. */
  report: (channelId: string, messageId: string, reason: ReportReason, note?: string) =>
    call<ReportWire>("POST", `channels/${enc(channelId)}/messages/${enc(messageId)}/reports`, {
      body: note ? { reason, note } : { reason },
    }),
  /** Ask the moderators to look again at the caller's own hidden message. */
  appeal: (channelId: string, messageId: string, note?: string) =>
    call<void>("POST", `channels/${enc(channelId)}/messages/${enc(messageId)}/appeal`, { body: note ? { note } : {} }),
  /** Moderation queue of the channels the caller moderates (empty when none). */
  reportQueue: (communityId: string, state: ReportState, cursor?: string) =>
    call<ReportQueueWire>("GET", `communities/${enc(communityId)}/reports`, { query: { state, cursor, limit: 20 } }),
  /** One decision closes every open report of the message. */
  resolveReport: (reportId: string, action: "DISMISS" | "DELETE_MESSAGE") =>
    call<{ closed: number }>("POST", `reports/${enc(reportId)}/resolve`, { body: { action } }),
  markRead: (channelId: string, seq: number) => call<void>("PUT", `channels/${enc(channelId)}/read`, { body: { seq } }),
  /** #22: unread counters for the channel list (≤ 100 ids per call). */
  readStates: (channelIds: string[]) =>
    call<{ items: ReadStateWire[] }>("POST", "read-states/query", { body: { channel_ids: channelIds } }),
  /** #23: upload intent → a presigned PUT bound to Content-Type and Content-Length. */
  uploadIntent: (channelId: string, file: { name: string; type: string; size: number }) =>
    call<UploadIntentWire>("POST", `channels/${enc(channelId)}/uploads`, {
      body: { filename: file.name, content_type: file.type, size: file.size },
    }),
  /** #24: the server verifies the stored object before it can be attached. */
  completeUpload: (assetId: string) => call<void>("POST", `uploads/${enc(assetId)}/complete`),
  /** #25: short-lived download/preview URL (scan-checked server-side). */
  attachmentUrl: (assetId: string) => call<{ url: string; expires_at: string }>("GET", `attachments/${enc(assetId)}/url`),
};

export function newClientMessageId(): string {
  return crypto.randomUUID();
}
