"use client";

/**
 * Lens (AI-9, contracts/lens-api.md) through the BFF. Settings, sources,
 * bindings and feedback use the generic gateway; the Quick Ask stream uses
 * /api/bff/lens-ask (SSE). Lens decides who may do what.
 */

import { BffError, bffFetch } from "@/lib/bff/client";
import type { LensAuditView } from "@/lib/lens/audit";
import { SseParser } from "@/lib/search/sse";

const GW = "/api/gw/lens/v1";

export type LensSettings = {
  channel_id: string;
  lens_enabled: boolean;
  cloud_for_private: boolean;
  guest_visible: boolean;
  ai_enabled: boolean;
  consent_version: string;
  accepted_consent_version: string | null;
  resources: { attachments: number; bindings: number };
  budgets: { ask_used: number; ask_cap: number };
  version: number;
};

export type SourceKind = "ATTACHMENT" | "GITHUB" | "URL";
export type SourceState = "PENDING" | "ACTIVE" | "SYNCING" | "DEFERRED" | "PAUSED" | "ERROR" | "REVOKED" | "REMOVING";

export type LensSource = {
  id: string;
  kind: SourceKind;
  title: string;
  state: SourceState;
  sensitivity: "PUBLIC" | "PRIVATE";
  artifacts: number;
  last_synced_at: string | null;
  error_code: string | null;
};

export type PickRepo = {
  repo_id: number;
  full_name: string;
  private: boolean;
  permission: string;
  installation_id: number;
  default_branch: string;
  allowed_here: boolean;
};

export type PickList = { channel_id: string; items: PickRepo[]; install_url: string | null };

const ch = (id: string) => `${GW}/channels/${encodeURIComponent(id)}/lens`;

export function getLensSettings(channelId: string, signal?: AbortSignal) {
  return bffFetch<LensSettings>(ch(channelId), { signal });
}

export function putLensSettings(
  channelId: string,
  body: { lens_enabled: boolean; cloud_for_private: boolean; consent_version: string },
  version: number,
) {
  // Version 0 means no settings row yet: create without If-Match.
  return bffFetch<LensSettings>(ch(channelId), {
    method: "PUT",
    body,
    headers: version > 0 ? { "If-Match": String(version) } : undefined,
  });
}

export const LENS_SOURCES_PAGE = 50;

/** One page of a channel's sources (keyset on id); `cursor` is the previous page's `next_cursor`. */
export function listLensSources(channelId: string, cursor: string | null, signal?: AbortSignal) {
  const q = new URLSearchParams({ limit: String(LENS_SOURCES_PAGE) });
  if (cursor) q.set("cursor", cursor);
  return bffFetch<{ items: LensSource[]; next_cursor: string | null }>(`${ch(channelId)}/sources?${q}`, { signal });
}

export type LensAuditAction =
  | "LENS_ENABLED"
  | "LENS_DISABLED"
  | "SETTINGS_CHANGED"
  | "SOURCE_ADDED"
  | "SOURCE_REMOVED"
  | "SOURCE_REVOKED"
  | "SOURCE_PURGED"
  | "SYNC_REQUESTED";

export type LensAuditEvent = {
  id: string;
  at: string;
  actor_type: "USER" | "SYSTEM";
  actor_id: string | null;
  action: LensAuditAction;
  target_type: "CHANNEL" | "SOURCE";
  target_id: string | null;
  reason: string | null;
  details: { kind?: SourceKind; host?: string; sources_removed?: number; [key: string]: unknown };
};

/**
 * The channel's Lens audit trail, newest first, with the actors' names
 * (/api/bff/lens-audit; managers only, Lens answers 403 otherwise).
 */
export function listLensAudit(channelId: string, cursor: string | null, signal?: AbortSignal) {
  const q = new URLSearchParams({ channel_id: channelId });
  if (cursor) q.set("cursor", cursor);
  return bffFetch<LensAuditView>(`/api/bff/lens-audit?${q}`, { signal });
}

export function startGithubConnect(channelId: string) {
  return bffFetch<{ authorize_url: string }>(`${ch(channelId)}/github/start`, { method: "POST" });
}

export function getPickRepos(pickToken: string, signal?: AbortSignal) {
  return bffFetch<PickList>(`${GW}/github/pick/${encodeURIComponent(pickToken)}/repos`, { signal });
}

export function bindGithubRepo(
  channelId: string,
  body: { pick_token: string; repo_id: number; branch: string; path_globs: string[] },
) {
  return bffFetch<LensSource>(`${ch(channelId)}/bindings`, { method: "POST", body: { ...body, consent: true } });
}

export function addLensUrl(channelId: string, url: string) {
  return bffFetch<LensSource>(`${ch(channelId)}/urls`, { method: "POST", body: { url, consent: true } });
}

export function removeLensBinding(bindingId: string) {
  return bffFetch<void>(`${GW}/lens/bindings/${encodeURIComponent(bindingId)}`, { method: "DELETE" });
}

export function syncLensBinding(bindingId: string) {
  return bffFetch<void>(`${GW}/lens/bindings/${encodeURIComponent(bindingId)}/sync`, { method: "POST" });
}

export type LensFeedbackReason = "INACCURATE" | "MISSING_SOURCE" | "NOT_USEFUL" | "WRONG_CITATION";

export function sendLensFeedback(askId: string, rating: 1 | -1, reason?: LensFeedbackReason) {
  return bffFetch<void>(`${GW}/lens/asks/${encodeURIComponent(askId)}/feedback`, {
    method: "POST",
    body: reason ? { rating, reason } : { rating },
  });
}

export type LensEvidence = {
  ref: string;
  kind: SourceKind | "MESSAGE";
  title?: string;
  anchor?: string;
  url?: string | null;
  asset_id?: string;
  message_id?: string;
  channel_id?: string;
  sensitivity?: "PUBLIC" | "PRIVATE";
};

export type LensAskStatus = "ANSWERED" | "INSUFFICIENT_EVIDENCE" | "REFUSED";

export type LensAskDone = {
  ask_id?: string;
  answer_md?: string;
  status: LensAskStatus;
  evidence?: LensEvidence[];
  model_scope?: "cloud" | "local" | "cloud_private";
  limitations?: string | null;
};

export type LensAskHandlers = {
  onEvidence?: (items: LensEvidence[]) => void;
  onDelta?: (text: string) => void;
  onDone?: (d: LensAskDone) => void;
  onError?: (code: string) => void;
};

/**
 * Streams one Lens answer. Resolves when the stream ends; abort `signal` to
 * stop (the BFF aborts Lens, which stops generation). Returns the ask id.
 */
export async function askLensStream(
  channelId: string,
  question: string,
  handlers: LensAskHandlers,
  signal: AbortSignal,
): Promise<string | null> {
  const res = await fetch("/api/bff/lens-ask", {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "text/event-stream" },
    body: JSON.stringify({ channel_id: channelId, question }),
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
  const askId = res.headers.get("x-ask-id");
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
      if (ev.event === "evidence") handlers.onEvidence?.((data as { items: LensEvidence[] }).items ?? []);
      else if (ev.event === "delta") handlers.onDelta?.((data as { text: string }).text ?? "");
      else if (ev.event === "done") {
        finished = true;
        handlers.onDone?.(data as LensAskDone);
      } else if (ev.event === "error") {
        finished = true;
        handlers.onError?.((data as { error?: string }).error ?? "model_unavailable");
      }
    }
  }
  if (!finished) handlers.onError?.("stream_ended");
  return askId;
}
