/**
 * Server-only Messaging upstream call for the BFF. Do not import from client components.
 * Same contract as communityFetch: Bearer from the session, 8s timeout, no cache,
 * upstream {error,message} preserved as IdentityApiError.
 */

import { IdentityApiError } from "@/lib/api/errors";
import { messagingUrl } from "@/lib/messaging-url";

const DEFAULT_MS = 8_000;

/** Request headers the BFF forwards (optimistic concurrency + idempotency only). */
const FORWARDED = ["if-match", "idempotency-key", "content-type"] as const;

export type MessagingUpstream = { status: number; body: unknown };

export async function messagingFetch(
  accessToken: string,
  servicePathWithQuery: string,
  init: { method: string; headers: Headers; body?: string; timeoutMs?: number },
): Promise<MessagingUpstream> {
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), init.timeoutMs ?? DEFAULT_MS);
  const headers: Record<string, string> = {
    Accept: "application/json",
    Authorization: `Bearer ${accessToken}`,
  };
  for (const h of FORWARDED) {
    const v = init.headers.get(h);
    if (v) headers[h] = v;
  }
  try {
    const res = await fetch(messagingUrl(servicePathWithQuery), {
      method: init.method,
      headers,
      body: init.body,
      signal: ctrl.signal,
      cache: "no-store",
    });
    if (!res.ok) {
      let code = "http_error";
      let message = res.statusText || "Request failed";
      try {
        const body = (await res.json()) as { error?: string; message?: string };
        if (body.error) code = body.error;
        if (body.message) message = body.message;
      } catch {
        /* non-JSON error body */
      }
      throw new IdentityApiError(res.status, code, message);
    }
    if (res.status === 204) return { status: 204, body: null };
    return { status: res.status, body: await res.json() };
  } catch (err) {
    if (err instanceof IdentityApiError) throw err;
    if (err instanceof Error && err.name === "AbortError") {
      throw new IdentityApiError(504, "timeout", "Messaging upstream timeout");
    }
    throw new IdentityApiError(0, "network_error", err instanceof Error ? err.message : "Network error");
  } finally {
    clearTimeout(timer);
  }
}
