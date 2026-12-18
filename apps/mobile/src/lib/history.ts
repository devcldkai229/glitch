/**
 * Channel history operations on the query cache (one merged list per
 * channel, see history-merge.ts). Fetches are small and never overlap for
 * the same channel: a burst of realtime events costs one catch-up.
 */
import * as Crypto from "expo-crypto";
import type { MessageWire, ProfilesWire, StickerWire } from "@glitch/client/messaging/wire";
import { messaging } from "./bff";
import { uploadAttachment, type ReadyFile } from "./upload";
import { queryClient, qk } from "./query";
import {
  dropPending,
  EMPTY_HISTORY,
  firstSeq,
  lastSeq,
  mergeHistory,
  pendingMessage,
  type ChannelHistory,
} from "./history-merge";

const PAGE = 50;

const get = (channelId: string) => queryClient.getQueryData<ChannelHistory>(qk.history(channelId));
const set = (channelId: string, fn: (h: ChannelHistory) => ChannelHistory) =>
  queryClient.setQueryData<ChannelHistory>(qk.history(channelId), (h) => fn(h ?? EMPTY_HISTORY));

/** The query function: latest page on first open, then a catch-up from the cache. */
export async function loadLatest(channelId: string): Promise<ChannelHistory> {
  const cached = get(channelId);
  if (cached && cached.items.length > 0) {
    await catchUp(channelId);
    return get(channelId) ?? cached;
  }
  const page = await messaging.history(channelId, { limit: PAGE });
  return mergeHistory(EMPTY_HISTORY, page.items, page.profiles, { hasMoreBefore: page.has_more_before ?? page.items.length >= PAGE });
}

const olderRunning = new Set<string>();
/** Older messages for the top of the list. */
export async function loadOlder(channelId: string): Promise<void> {
  const h = get(channelId);
  if (!h || !h.hasMoreBefore || olderRunning.has(channelId)) return;
  olderRunning.add(channelId);
  try {
    const before = firstSeq(h);
    const page = await messaging.history(channelId, { before_seq: before || undefined, limit: PAGE });
    set(channelId, (cur) =>
      mergeHistory(cur, page.items, page.profiles, {
        hasMoreBefore: page.has_more_before ?? page.items.length >= PAGE,
        keepOldest: true,
      }),
    );
  } finally {
    olderRunning.delete(channelId);
  }
}

const catchUps = new Map<string, Promise<void>>();
/** New messages after the last known seq (realtime, app return). One at a time per channel. */
export function catchUp(channelId: string): Promise<void> {
  const running = catchUps.get(channelId);
  if (running) return running;
  const p = (async () => {
    for (let round = 0; round < 10; round++) {
      const after = lastSeq(get(channelId));
      if (!after) {
        await queryClient.invalidateQueries({ queryKey: qk.history(channelId) });
        return;
      }
      const page = await messaging.history(channelId, { after_seq: Math.floor(after), limit: PAGE });
      set(channelId, (cur) => mergeHistory(cur, page.items, page.profiles));
      if (page.reset) {
        // Retention cut the gap: start again from the latest page.
        queryClient.setQueryData(qk.history(channelId), EMPTY_HISTORY);
        await queryClient.invalidateQueries({ queryKey: qk.history(channelId) });
        return;
      }
      if (!page.has_more_after) return;
    }
  })().finally(() => catchUps.delete(channelId));
  catchUps.set(channelId, p);
  return p;
}

/** Re-reads a few messages around `seq` (an edit, delete, reaction or scan result). */
export async function refreshWindow(channelId: string, seq: number): Promise<void> {
  const h = get(channelId);
  if (!h || h.items.length === 0 || seq < firstSeq(h)) return; // not loaded: nothing to fix
  const page = await messaging.history(channelId, { after_seq: Math.max(0, seq - 1), limit: 1 });
  set(channelId, (cur) => mergeHistory(cur, page.items, page.profiles));
}

/** Sends with an optimistic row; the real message replaces it. Files upload first, together. */
export async function sendMessage(
  channelId: string,
  authorId: string,
  body: string,
  replyToId?: string | null,
  files: ReadyFile[] = [],
): Promise<string> {
  const clientId = Crypto.randomUUID();
  set(channelId, (h) => mergeHistory(h, [pendingMessage(channelId, clientId, authorId, body, lastSeq(h))], undefined));
  try {
    const attachmentIds = files.length ? await Promise.all(files.map((f) => uploadAttachment(channelId, f))) : undefined;
    const sent = await messaging.send(channelId, {
      client_message_id: clientId,
      body,
      format: "MARKDOWN",
      reply_to_id: replyToId ?? null,
      attachment_ids: attachmentIds,
    });
    set(channelId, (h) => mergeHistory(dropPending(h, clientId), [sent], sent.profiles));
    return sent.id;
  } catch (err) {
    set(channelId, (h) => dropPending(h, clientId));
    throw err;
  }
}

/** Sends a catalog sticker (empty body), shown at once and replaced by the server's row. */
export async function sendSticker(channelId: string, authorId: string, sticker: StickerWire, replyToId?: string | null): Promise<string> {
  const clientId = Crypto.randomUUID();
  set(channelId, (h) => mergeHistory(h, [{ ...pendingMessage(channelId, clientId, authorId, "", lastSeq(h)), sticker }], undefined));
  try {
    const sent = await messaging.send(channelId, { client_message_id: clientId, body: "", reply_to_id: replyToId ?? null, sticker_id: sticker.id });
    set(channelId, (h) => mergeHistory(dropPending(h, clientId), [sent], sent.profiles));
    return sent.id;
  } catch (err) {
    set(channelId, (h) => dropPending(h, clientId));
    throw err;
  }
}

/** Edits a message (If-Match on its version) and puts the result in the list. */
export async function editMessage(channelId: string, m: MessageWire, body: string): Promise<void> {
  const updated = await messaging.edit(channelId, m.id, body, m.version);
  applyMessage(channelId, updated, updated.profiles);
}

/** Puts one server message into the channel list (edit, delete, pin results). */
export function applyMessage(channelId: string, m: MessageWire, profiles?: ProfilesWire): void {
  if (get(channelId)) set(channelId, (h) => mergeHistory(h, [m], profiles));
}
