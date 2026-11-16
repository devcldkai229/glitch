/**
 * Browser client for the Messaging BFF (`/api/messaging/*`). Same-origin
 * cookie session; the BFF attaches the access token server-side.
 */

import { MessagingError } from "./errors";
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
  let res: Response;
  try {
    res = await fetch(url, {
      method,
      headers,
      body: opts?.body === undefined ? undefined : JSON.stringify(opts.body),
      credentials: "same-origin",
      cache: "no-store",
    });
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
    const e = (data ?? {}) as { error?: string; message?: string };
    throw new MessagingError(res.status, e.error ?? "http_error", e.message ?? res.statusText);
  }
  return data as T;
}

const enc = encodeURIComponent;

export type SendBody = {
  client_message_id: string;
  body: string;
  format?: "PLAIN" | "MARKDOWN";
  reply_to_id?: string | null;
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
  markRead: (channelId: string, seq: number) => call<void>("PUT", `channels/${enc(channelId)}/read`, { body: { seq } }),
};

export function newClientMessageId(): string {
  return crypto.randomUUID();
}
