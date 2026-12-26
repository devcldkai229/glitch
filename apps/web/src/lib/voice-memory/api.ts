/** Voice Memory (AI-11) wire types and calls through the BFF gateway. */

import { bffFetch } from "@/lib/bff/client";

export type MeetingDecision = "GRANTED" | "DECLINED" | "WITHDRAWN";
export type MeetingStatus =
  | "AWAITING_CONSENT"
  | "STARTING"
  | "ACTIVE"
  | "PAUSED_CONSENT"
  | "DEGRADED"
  | "FINALIZING"
  | "READY"
  | "PARTIAL"
  | "FAILED"
  | "DELETING"
  | "DELETED";

export type MeetingWire = {
  id: string;
  channel_id: string;
  community_id: string;
  title: string | null;
  status: MeetingStatus;
  end_reason: string | null;
  requested_by: string;
  visibility: "PARTICIPANTS" | "CHANNEL" | string;
  published_at: string | null;
  capture_epoch: number;
  policy_version: number;
  created_at: string;
  started_at: string | null;
  capture_ended_at: string | null;
  finalized_at: string | null;
  retain_until: string | null;
  is_requester: boolean | null;
  purpose: "MEETING_NOTES";
  retention_days: number;
};

export type LiveMeetingWire = MeetingWire & {
  my_decision: MeetingDecision | null;
  consent: {
    granted: number;
    missing: number;
    refused: number;
    participants: { user_id: string; decision: MeetingDecision | null }[];
  };
};

export type ItemKind = "DECISION" | "ACTION" | "TOPIC" | "QUESTION";

export type MeetingItemWire = {
  id: string;
  kind: ItemKind;
  key: string;
  state: string;
  statement: string;
  evidence: string[];
  first_ms: number;
  last_ms: number;
  assignee_id: string | null;
  assignee: string | null;
  due_phrase: string | null;
  supersedes_id: string | null;
  confirmed: boolean | null;
  /** A confirmed action item ticked done by its assignee or confirmer. */
  done?: boolean;
  version: number;
};

export type MyActionWire = MeetingItemWire & {
  confirmed_at: string;
  session: { id: string; channel_id: string; community_id: string; title: string | null; started_at: string | null };
};

export type MeetingReportWire = {
  session: MeetingWire;
  access: {
    scope: "FULL" | "PRESENT_ONLY";
    summary_visible: boolean;
    can_manage: boolean;
    intervals: { from_ms: number; to_ms: number | null }[];
  };
  participants: { user_id: string; label: string; name: string | null }[];
  items: MeetingItemWire[];
  report: {
    revision: number;
    status: string;
    model: string | null;
    created_at: string;
    content: {
      title?: string;
      summary: string | null;
      summary_cited?: string[];
      /** E# label → item id, limited to items this reader sees. */
      citations: Record<string, string>;
      chapters: { window: number; start_ms: number; end_ms: number; title: string; notes: string }[];
    };
  } | null;
  coverage?: {
    segments: number;
    first_ms: number;
    last_ms: number;
    speech_ms: number;
    gaps: Record<string, { count: number; ms: number }>;
  };
  gaps?: { participant_id: string | null; start_ms: number; end_ms: number; reason: string }[];
};

export type TranscriptWire = {
  segments: {
    segment_id: string;
    participant_id: string;
    speaker: string;
    start_ms: number;
    end_ms: number;
    language: string | null;
    text: string;
  }[];
  next_from_ms: number | null;
};

export type CitationWire =
  | { ref: string; type: "segment"; segment_id: string; start_ms: number; end_ms: number; speaker: string; text: string }
  | { ref: string; type: "item"; item_id: string; kind: ItemKind; start_ms: number }
  | { ref: string; type: "window"; seq: number; start_ms: number; end_ms: number }
  | { ref: string; type: "message"; channel_id: string; message_ids: string[]; created_at: string; text: string };

export type AnswerWire = { answer: string; abstained: boolean; citations: CitationWire[]; model: string | null };

const base = "/api/gw/voicememory/v1/meetings";
const sid = (id: string) => `${base}/${encodeURIComponent(id)}`;

export function liveMeeting(channelId: string) {
  return bffFetch<{ session: LiveMeetingWire | null; capture_enabled: boolean }>(
    `${base}/channels/${encodeURIComponent(channelId)}/live`,
  );
}

export function requestMeeting(channelId: string) {
  return bffFetch<LiveMeetingWire>(base, { method: "POST", body: { channel_id: channelId } });
}

export function decideMeeting(id: string, decision: MeetingDecision) {
  return bffFetch<LiveMeetingWire>(`${sid(id)}/consent`, { method: "POST", body: { decision } });
}

export function stopMeeting(id: string) {
  return bffFetch<MeetingWire>(`${sid(id)}/stop`, { method: "POST" });
}

export function meetingHistory(channelId: string, before?: string | null) {
  const qs = before ? `?${new URLSearchParams({ before })}` : "";
  return bffFetch<{ items: MeetingWire[]; next: string | null }>(`${base}/channels/${encodeURIComponent(channelId)}${qs}`);
}

export function meetingReport(id: string) {
  return bffFetch<MeetingReportWire>(sid(id));
}

export function meetingTranscript(id: string, fromMs = 0) {
  return bffFetch<TranscriptWire>(`${sid(id)}/transcript?${new URLSearchParams({ from_ms: String(fromMs), limit: "200" })}`);
}

export function askMeeting(id: string, question: string, includeChat: boolean) {
  return bffFetch<AnswerWire>(`${sid(id)}/ask`, { method: "POST", body: { question, include_chat: includeChat } });
}

export function catchUp(id: string, sinceMs: number) {
  return bffFetch<AnswerWire>(`${sid(id)}/catch-up`, { method: "POST", body: { since_ms: Math.max(0, Math.floor(sinceMs)) } });
}

export type ItemMove = "CONFIRMED_BY_USER" | "REVOKED" | "CONFIRMED" | "REJECTED";

export function confirmItem(id: string, item: MeetingItemWire, state: ItemMove) {
  return bffFetch<MeetingItemWire>(`${sid(id)}/items/${encodeURIComponent(item.id)}/confirm`, {
    method: "POST",
    body: { state, expected_version: item.version },
  });
}

export function setItemDone(sessionId: string, item: MeetingItemWire, done: boolean) {
  return bffFetch<MeetingItemWire>(`${sid(sessionId)}/items/${encodeURIComponent(item.id)}/done`, {
    method: "POST",
    body: { done, expected_version: item.version },
  });
}

/** Confirmed action items assigned to me across meetings (open or done). */
export function myActionItems(status: "open" | "done", cursor?: string | null) {
  const qs = new URLSearchParams({ status, limit: "20" });
  if (cursor) qs.set("cursor", cursor);
  return bffFetch<{ items: MyActionWire[]; next_cursor: string | null }>(`${base}/me/action-items?${qs}`);
}

export function publishMeeting(id: string) {
  return bffFetch<MeetingWire>(`${sid(id)}/publish`, { method: "POST" });
}

export function deleteMeeting(id: string) {
  return bffFetch<{ id: string; status: MeetingStatus }>(sid(id), { method: "DELETE" });
}

/**
 * Spoken briefing synthesized by Voice Memory (local Piper). Null when the
 * service cannot speak right now; the caller falls back to the browser voice.
 */
export async function briefingAudio(id: string): Promise<Blob | null> {
  try {
    const res = await fetch(`/api/bff/meeting-briefing?${new URLSearchParams({ session: id })}`, {
      method: "POST",
      cache: "no-store",
    });
    const type = res.headers.get("content-type") ?? "";
    return res.ok && type.startsWith("audio/wav") ? await res.blob() : null;
  } catch {
    return null;
  }
}

export function meetingEventsUrl(id: string): string {
  return `/api/bff/meeting-events?${new URLSearchParams({ session: id })}`;
}
