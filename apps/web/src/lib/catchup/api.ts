/** Catch-up (AI-5, no Radio) wire types and calls through the BFF gateway (`/api/gw/catchup`). */

import { bffFetch } from "@/lib/bff/client";

export type CatchupEntryWire = { text: string; message_ids: string[]; channel_id?: string };
export type CatchupHighlightWire = { title: string; why?: string; message_ids: string[]; channel_id?: string };
export type CatchupChannelWire = { channel_id: string; bullets: CatchupEntryWire[]; unread?: number };

export type CatchupDigestWire = {
  community_id: string;
  kind: "ON_DEMAND" | "DAILY";
  digest_id: string | null;
  quiet: boolean;
  unread_total: number;
  generated_by?: "model" | "fallback";
  covered: { channel_id: string; from_seq?: number; to_seq?: number }[];
  highlights: CatchupHighlightWire[];
  for_you: CatchupEntryWire[];
  channels: CatchupChannelWire[];
};

export type CatchupOverviewItem = {
  community_id: string;
  unread: number;
  channels_with_unread: number;
  mentions: number;
  ai_enabled: boolean;
  worth_catching_up: boolean;
};

export type DailyDigestWire = {
  date: string;
  state: "PENDING" | "DONE" | "SKIPPED" | "FAILED" | "NONE";
  digests: CatchupDigestWire[];
};

export type CatchupSettingsWire = {
  daily_enabled: boolean;
  delivery_local_time: string;
  timezone: string;
  language: "vi" | "en";
  version: number;
};

export type FeedbackReason = "INACCURATE" | "MISSED_IMPORTANT" | "TOO_LONG" | "NOT_USEFUL";

/** SSE `scope` and `channel` events (metadata and points as they are found). */
export type CatchupScopeEvent = { channels: { channel_id: string; unread: number }[]; unread_total: number };
export type CatchupChannelEvent = { channel_id: string; bullets: CatchupEntryWire[] };

const base = "/api/gw/catchup/v1";
const e = encodeURIComponent;

export function catchupOverview(communityIds: string[]) {
  const qs = new URLSearchParams();
  for (const id of communityIds.slice(0, 50)) qs.append("community_id", id);
  return bffFetch<{ items: CatchupOverviewItem[] }>(`${base}/me/catchup/overview?${qs}`);
}

export function dailyDigest(date?: string | null) {
  const tail = date ? `?date=${e(date)}` : "";
  return bffFetch<DailyDigestWire>(`${base}/me/daily-digest${tail}`);
}

export function getCatchupSettings() {
  return bffFetch<CatchupSettingsWire>(`${base}/me/catchup-settings`);
}

export function putCatchupSettings(body: Omit<CatchupSettingsWire, "version">, version: number) {
  // Version 0 means "no settings yet": create without If-Match.
  return bffFetch<CatchupSettingsWire>(`${base}/me/catchup-settings`, {
    method: "PUT",
    body,
    headers: version > 0 ? { "If-Match": `"${version}"` } : undefined,
  });
}

export function sendDigestFeedback(digestId: string, rating: 1 | -1, reason?: FeedbackReason | null) {
  return bffFetch<void>(`${base}/digests/${e(digestId)}/feedback`, {
    method: "POST",
    body: reason ? { rating, reason } : { rating },
  });
}

/** Same-origin SSE URL of a community's catch-up (EventSource carries the cookie). */
export function catchupEventsUrl(communityId: string): string {
  return `/api/bff/catchup-events?community=${e(communityId)}`;
}
