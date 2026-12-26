/** Q&A (AI-3) wire types and calls through the BFF gateway (`/api/gw/qa`). */

import { bffFetch } from "@/lib/bff/client";

export type QaMode = "OFF" | "SUGGEST" | "PUBLIC_REPLY";
export type QaVerdict = "HELPFUL" | "NOT_HELPFUL" | "WRONG";
export type CardStatus = "PUBLISHED" | "DRAFT" | "NEEDS_REVIEW" | "STALE" | "ARCHIVED";

export type QaConfigWire = {
  channel_id: string;
  community_id: string;
  mode: QaMode;
  min_confidence: number;
  public_delay_s: number;
  updated_at: string | null;
  version: number;
};

export type QaSourceWire = { ref: string | null; message_id: string | null; channel_id: string | null };

export type QaSuggestionWire = {
  id: string;
  message_id: string;
  channel_id: string;
  mode: "SUGGEST" | "PUBLIC_REPLY";
  answer_md: string;
  confidence: number;
  sources: QaSourceWire[];
  card_ids: string[];
  bot_message_id: string | null;
  state: "DELIVERED" | "PROMOTED" | "RETRACTED";
  created_at: string;
  is_asker: boolean;
};

export type KnowledgeCardWire = {
  id: string;
  community_id: string;
  channel_id: string;
  title: string;
  question: string;
  answer_md: string;
  tags: string[];
  source_message_ids: string[];
  status: CardStatus;
  confidence: number | null;
  origin: string;
  revision: number;
  created_at: string;
  updated_at: string;
  version: number;
};

export type QaStatsWire = {
  questions: number;
  suggested: number;
  answered_by_human: number;
  resolved: number;
  skipped: number;
  public_replies: number;
  helpful: number;
  not_helpful: number;
  cards_published: number;
  cards_review: number;
};

/** Realtime `qa.suggestion` payload, sent to the asker only. */
export type QaSuggestionEvent = {
  message_id: string;
  suggestion_id: string;
  answer_md: string;
  sources: QaSourceWire[];
  confidence: number;
  mode: "SUGGEST" | "PUBLIC_REPLY";
};

/** Window event the realtime provider fires for each `qa.suggestion` frame. */
export const QA_SUGGESTION_EVENT = "glitch:qa-suggestion";

const base = "/api/gw/qa/v1";
const e = encodeURIComponent;
const ifMatch = (version: number) => ({ "If-Match": `"${version}"` });

export function getQaConfig(channelId: string) {
  return bffFetch<QaConfigWire>(`${base}/channels/${e(channelId)}/qa-config`);
}

export function putQaConfig(
  channelId: string,
  body: { mode: QaMode; min_confidence: number; public_delay_s: number },
  version: number,
) {
  // Version 0 means "no config yet": create without If-Match.
  return bffFetch<QaConfigWire>(`${base}/channels/${e(channelId)}/qa-config`, {
    method: "PUT",
    body,
    headers: version > 0 ? ifMatch(version) : undefined,
  });
}

export function mySuggestions(channelId: string) {
  return bffFetch<{ items: QaSuggestionWire[] }>(`${base}/channels/${e(channelId)}/qa-suggestions/mine`);
}

/** The suggestion of a question message (its asker; any reader once public). */
export function suggestionForQuestion(messageId: string) {
  return bffFetch<QaSuggestionWire>(`${base}/messages/${e(messageId)}/qa-suggestion`);
}

export function sendFeedback(suggestionId: string, verdict: QaVerdict) {
  return bffFetch<void>(`${base}/suggestions/${e(suggestionId)}/feedback`, { method: "POST", body: { verdict } });
}

export function promoteSuggestion(suggestionId: string) {
  return bffFetch<QaSuggestionWire>(`${base}/suggestions/${e(suggestionId)}/promote`, { method: "POST" });
}

export function retractSuggestion(suggestionId: string) {
  return bffFetch<QaSuggestionWire>(`${base}/suggestions/${e(suggestionId)}/retract`, { method: "POST" });
}

export function resolveQuestion(messageId: string, answerMessageIds: string[] = []) {
  return bffFetch<{ message_id: string; curation_queued: boolean }>(`${base}/questions/${e(messageId)}/resolve`, {
    method: "POST",
    body: { answer_message_ids: answerMessageIds },
  });
}

export function listKnowledgeCards(
  communityId: string,
  opts: { status?: CardStatus | null; q?: string; cursor?: string | null; limit?: number } = {},
) {
  const qs = new URLSearchParams();
  if (opts.status) qs.set("status", opts.status);
  if (opts.q?.trim()) qs.set("q", opts.q.trim().slice(0, 100));
  if (opts.cursor) qs.set("cursor", opts.cursor);
  qs.set("limit", String(opts.limit ?? 20));
  return bffFetch<{ items: KnowledgeCardWire[]; next_cursor: string | null }>(
    `${base}/communities/${e(communityId)}/knowledge-cards?${qs}`,
  );
}

export function patchKnowledgeCard(
  cardId: string,
  version: number,
  patch: { title?: string; answer_md?: string; tags?: string[]; status?: "DRAFT" | "PUBLISHED" | "ARCHIVED" },
) {
  return bffFetch<KnowledgeCardWire>(`${base}/knowledge-cards/${e(cardId)}`, {
    method: "PATCH",
    body: patch,
    headers: ifMatch(version),
  });
}

export function qaStats(communityId: string, from?: string, to?: string) {
  const qs = new URLSearchParams();
  if (from) qs.set("from", from);
  if (to) qs.set("to", to);
  const tail = qs.size ? `?${qs}` : "";
  return bffFetch<QaStatsWire>(`${base}/communities/${e(communityId)}/qa-stats${tail}`);
}
