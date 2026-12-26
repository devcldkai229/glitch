/** Interpreter (AI-10) wire types and calls through the BFF gateway. */

import { bffFetch } from "@/lib/bff/client";

export type TranslationWire = {
  message_id: string;
  message_version: number;
  source_language: string;
  target_language: string;
  translation: string;
  same_language: boolean;
  quality_flags: string[];
  model: string;
  ai_generated: boolean;
  cached: boolean;
};

export function translateMessage(channelId: string, messageId: string, targetLanguage?: string, signal?: AbortSignal) {
  return bffFetch<TranslationWire>("/api/gw/interpreter/v1/translate", {
    method: "POST",
    body: { channel_id: channelId, message_id: messageId, ...(targetLanguage ? { target_language: targetLanguage } : {}) },
    signal,
  });
}

export type SpeechDecision = "GRANTED" | "DECLINED" | "WITHDRAWN";
export type SpeechStatus =
  | "AWAITING_CONSENT"
  | "STARTING"
  | "ACTIVE"
  | "PAUSED_CONSENT"
  | "DEGRADED"
  | "STOPPING"
  | "ENDED"
  | "FAILED";

export type SpeechSessionWire = {
  id: string;
  channel_id: string;
  status: SpeechStatus;
  end_reason: string | null;
  requested_by: string;
  capture_epoch: number;
  started_at: string | null;
  created_at: string;
  my_decision: SpeechDecision | null;
  consent: {
    granted: number;
    missing: number;
    refused: number;
    participants: { user_id: string; decision: SpeechDecision | null }[];
  };
  retention: "NONE";
};

export function channelSession(channelId: string) {
  return bffFetch<{ session: SpeechSessionWire | null }>(
    `/api/gw/interpreter/v1/speech/channels/${encodeURIComponent(channelId)}/session`,
  );
}

export function requestSession(channelId: string) {
  return bffFetch<SpeechSessionWire>("/api/gw/interpreter/v1/speech/sessions", {
    method: "POST",
    body: { channel_id: channelId },
  });
}

export function decideSession(sessionId: string, decision: SpeechDecision) {
  return bffFetch<SpeechSessionWire>(`/api/gw/interpreter/v1/speech/sessions/${encodeURIComponent(sessionId)}/consent`, {
    method: "POST",
    body: { decision },
  });
}

export function stopSession(sessionId: string) {
  return bffFetch<SpeechSessionWire>(`/api/gw/interpreter/v1/speech/sessions/${encodeURIComponent(sessionId)}/stop`, {
    method: "POST",
  });
}

/** One caption event from the SSE stream (original segment or a translation). */
export type CaptionWire = {
  type: "segment" | "translation";
  segment_id: string;
  participant_id: string;
  capture_epoch: number;
  start_ms: number;
  end_ms: number;
  text: string;
  /** segment: the spoken language; translation: the target. */
  language?: string;
  target_locale?: string;
  source_language?: string;
  original?: string;
  quality_flags?: string[];
};

export function captionsUrl(sessionId: string, mode: "original" | "translated", lang?: string | null): string {
  const qs = new URLSearchParams({ session: sessionId, mode });
  if (lang) qs.set("lang", lang);
  return `/api/bff/captions?${qs}`;
}
