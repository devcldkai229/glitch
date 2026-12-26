/**
 * Pure request/response shaping for the two Lens BFF routes (AI-9 D2):
 * `/api/bff/lens-ask` (SSE proxy) and `/api/bff/lens-github/callback`.
 * Kept free of Next.js and path aliases so `node --test` can load it.
 * Lens stays the authority: these helpers only validate shape and map errors.
 */

export const MAX_QUESTION = 2000;
export const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const CODE_RE = /^[A-Za-z0-9_-]{1,100}$/;
export const STATE_RE = /^[A-Za-z0-9_-]{20,128}$/;
const ERROR_CODE_RE = /^[a-z_]{1,40}$/;

export type BffFailure = { status: number; error: string; message: string };

/** Validates the ask body; the question is trimmed, the channel id lowercased. */
export function parseAskBody(raw: string): { channelId: string; question: string } | BffFailure {
  let parsed: { channel_id?: unknown; question?: unknown };
  try {
    parsed = JSON.parse(raw) as typeof parsed;
  } catch {
    return { status: 400, error: "invalid_input", message: "JSON body required" };
  }
  if (parsed === null || typeof parsed !== "object") {
    return { status: 400, error: "invalid_input", message: "JSON body required" };
  }
  const channelId = typeof parsed.channel_id === "string" ? parsed.channel_id : "";
  const question = typeof parsed.question === "string" ? parsed.question.trim() : "";
  if (!UUID_RE.test(channelId)) return { status: 400, error: "invalid_input", message: "channel_id must be a UUID" };
  if (!question || question.length > MAX_QUESTION) {
    return { status: 400, error: "invalid_input", message: "question must be 1-2000 characters" };
  }
  return { channelId: channelId.toLowerCase(), question };
}

/**
 * Error answer for a Lens reply that is not an event stream. Lens's own code
 * and message pass through (FastAPI may nest them under `detail`); a 2xx that
 * is not a stream is a bad gateway.
 */
export function upstreamFailure(status: number, ok: boolean, text: string): BffFailure {
  let error = "http_error";
  let message = `lens answered ${status}`;
  try {
    const b = JSON.parse(text) as { error?: unknown; message?: unknown; detail?: { error?: unknown; message?: unknown } };
    const e = b && typeof b.detail === "object" && b.detail !== null ? b.detail : b;
    if (typeof e?.error === "string" && ERROR_CODE_RE.test(e.error)) error = e.error;
    if (typeof e?.message === "string") message = e.message.slice(0, 300);
  } catch {
    /* non-JSON error body */
  }
  return { status: ok ? 502 : status, error, message };
}

/** The ask id header is forwarded only when it is a UUID. */
export function safeAskId(v: string | null): string | null {
  return v && UUID_RE.test(v) ? v : null;
}

/** GitHub's redirect: denied, malformed, or a code and state to send to Lens. */
export function callbackInput(q: URLSearchParams): { code: string; state: string } | { error: string } {
  if (q.get("error")) return { error: "github_denied" };
  const code = q.get("code") ?? "";
  const state = q.get("state") ?? "";
  if (!CODE_RE.test(code) || !STATE_RE.test(state)) return { error: "invalid_state" };
  return { code, state };
}

/** Lens refused the callback: its error code when well-formed, else by status. */
export function callbackFailure(status: number, body: unknown): string {
  const fallback = status >= 500 ? "unavailable" : "invalid_state";
  const err = body && typeof body === "object" ? (body as { error?: unknown }).error : undefined;
  return typeof err === "string" && ERROR_CODE_RE.test(err) ? err : fallback;
}

/** Fragment for the picker after a successful callback, or an error when Lens answered nonsense. */
export function pickFragment(body: unknown): { pick: string; channel: string } | { error: string } {
  const b = (body && typeof body === "object" ? body : {}) as { pick_token?: unknown; channel_id?: unknown };
  const pick = typeof b.pick_token === "string" ? b.pick_token : "";
  const channel = typeof b.channel_id === "string" ? b.channel_id : "";
  if (!STATE_RE.test(pick) || !UUID_RE.test(channel)) return { error: "unavailable" };
  return { pick, channel };
}
