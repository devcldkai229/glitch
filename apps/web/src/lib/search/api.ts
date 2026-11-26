"use client";

/**
 * Search & Ask (AI-2) through the BFF. Lexical search and ask follow-ups use
 * the generic gateway; the answer stream uses /api/bff/ask (SSE).
 */

import { BffError, bffFetch } from "@/lib/bff/client";
import { SseParser } from "@/lib/search/sse";

const GW = "/api/gw/search/v1";

export type Segment = { text: string; hl: boolean };

export type SearchHit = {
  message_id: string;
  channel_id: string;
  seq: number;
  author_id: string | null;
  created_at: string;
  thread_root_id: string | null;
  snippet: Segment[];
};

export type SearchPage = { items: SearchHit[]; next_cursor: string | null };

export type SearchFilters = {
  channelId?: string;
  authorId?: string;
  from?: string;
  to?: string;
  hasAttachment?: boolean;
};

export function searchMessages(
  communityId: string,
  q: string,
  filters: SearchFilters,
  cursor: string | null,
  signal?: AbortSignal,
): Promise<SearchPage> {
  const p = new URLSearchParams({ q, community_id: communityId, limit: "20" });
  if (filters.channelId) p.set("channel_id", filters.channelId);
  if (filters.authorId) p.set("author_id", filters.authorId);
  if (filters.from) p.set("from", filters.from);
  if (filters.to) p.set("to", filters.to);
  if (filters.hasAttachment) p.set("has", "attachment");
  if (cursor) p.set("cursor", cursor);
  return bffFetch<SearchPage>(`${GW}/search?${p}`, { signal });
}

export type EvidenceItem = {
  id: string;
  message_id: string;
  channel_id: string;
  seq: number;
  created_at: string;
  snippet: string;
  message_ids: string[];
};

export type FallbackHit = { message_id: string; channel_id: string; seq: number; created_at: string; snippet: string };

export type AskState = "ANSWERED" | "ABSTAINED" | "DENIED" | "FAILED" | "CANCELLED";

export type AskDone = {
  state: AskState;
  reason?: string;
  cached?: boolean;
  citations?: { ref: string; message_id: string; channel_id: string; seq: number }[];
  fallback_hits?: FallbackHit[];
};

export type AskHandlers = {
  onMeta?: (m: { ask_id: string; scope_channels: number }) => void;
  onEvidence?: (items: EvidenceItem[]) => void;
  onDelta?: (text: string) => void;
  onDone?: (d: AskDone) => void;
};

/**
 * Streams one answer. Resolves when the stream ends; abort `signal` to stop
 * (the BFF then aborts Search, which stops generation and records CANCELLED).
 */
export async function askStream(
  body: { community_id: string; question: string; channel_ids?: string[] },
  handlers: AskHandlers,
  signal: AbortSignal,
): Promise<void> {
  const res = await fetch("/api/bff/ask", {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "text/event-stream" },
    body: JSON.stringify(body),
    credentials: "same-origin",
    cache: "no-store",
    signal,
  });
  if (!res.ok || !res.body) {
    let code = "http_error";
    let message = "Something went wrong";
    try {
      const b = (await res.json()) as { error?: string; message?: string };
      code = b.error ?? code;
      message = b.message ?? message;
    } catch {
      /* non-JSON */
    }
    throw new BffError(res.status, code, message);
  }
  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  const parser = new SseParser();
  let finished = false;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    for (const ev of parser.push(decoder.decode(value, { stream: true }))) {
      let data: unknown;
      try {
        data = JSON.parse(ev.data);
      } catch {
        continue;
      }
      if (ev.event === "meta") handlers.onMeta?.(data as { ask_id: string; scope_channels: number });
      else if (ev.event === "evidence") handlers.onEvidence?.((data as { items: EvidenceItem[] }).items);
      else if (ev.event === "delta") handlers.onDelta?.((data as { text: string }).text);
      else if (ev.event === "done") {
        finished = true;
        handlers.onDone?.(data as AskDone);
      }
    }
  }
  if (!finished) handlers.onDone?.({ state: "FAILED", reason: "STREAM_ENDED" });
}

export function cancelAsk(askId: string) {
  return bffFetch<{ status: string }>(`${GW}/ask/${encodeURIComponent(askId)}/cancel`, { method: "POST" });
}

export function sendAskFeedback(askId: string, rating: 1 | -1, issueType?: string) {
  return bffFetch<void>(`${GW}/ask/${encodeURIComponent(askId)}/feedback`, {
    method: "POST",
    body: issueType ? { rating, issue_type: issueType } : { rating },
  });
}
