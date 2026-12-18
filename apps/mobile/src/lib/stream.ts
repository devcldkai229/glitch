/**
 * Server-Sent Events from the BFF (Ask, Catch-up) on the phone. React
 * Native's fetch buffers the whole body; expo/fetch streams it, so evidence
 * and answer tokens appear as they are produced. Same session rules as
 * api.ts: header, credentials "omit", one refresh on a 401 before the stream
 * starts. Aborting `signal` stops the upstream generation too.
 */
import { fetch as streamFetch } from "expo/fetch";
import { SseParser, type SseEvent } from "@glitch/client/search/sse";
import { ApiError, refreshSession, SESSION_HEADER } from "./api";
import { BFF_URL, USER_AGENT } from "./config";
import { currentSession } from "./session";

export async function streamSse(
  method: "GET" | "POST",
  path: string,
  body: unknown,
  onEvent: (ev: SseEvent, data: unknown) => void,
  signal: AbortSignal,
): Promise<void> {
  const open = () => {
    const headers: Record<string, string> = { Accept: "text/event-stream", "User-Agent": USER_AGENT };
    if (body !== undefined) headers["Content-Type"] = "application/json";
    const s = currentSession();
    if (s) headers[SESSION_HEADER] = s.session;
    return streamFetch(`${BFF_URL}${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      credentials: "omit",
      signal,
    });
  };
  const s = currentSession();
  if (s && s.expiresAt - Date.now() < 6 * 60_000) await refreshSession();
  let res;
  try {
    res = await open();
    if (res.status === 401 && (await refreshSession()) === "ok") res = await open();
  } catch (err) {
    if (signal.aborted) return;
    throw err instanceof ApiError ? err : new ApiError(0, "network_error");
  }
  if (!res.ok || !res.body) {
    let code = "http_error";
    try {
      const b = (await res.json()) as { error?: string };
      code = b.error ?? code;
    } catch {
      /* not JSON */
    }
    throw new ApiError(res.status, code);
  }
  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  const parser = new SseParser();
  try {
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
        onEvent(ev, data);
      }
    }
  } catch (err) {
    if (signal.aborted) return;
    throw new ApiError(0, err instanceof Error ? "stream_error" : "network_error");
  }
}
