/**
 * Server-only upstream calls for the BFF: bounded timeout, no cache, Bearer
 * from the server session. Never import from client components.
 */

import { serviceUrl, type UpstreamService } from "@/lib/bff/services";
import { log } from "@/lib/log";

export const DEFAULT_TIMEOUT_MS = 8_000;

export type UpstreamResult = {
  status: number;
  headers: Headers;
  /** Raw body text ("" for 204). */
  text: string;
};

export class UpstreamError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = "UpstreamError";
  }
}

/** One upstream request; network failure → 502, timeout → 504 (UpstreamError). */
export async function upstreamRaw(
  service: UpstreamService,
  servicePathWithQuery: string,
  init: { method?: string; token?: string; headers?: Record<string, string>; body?: string; timeoutMs?: number },
): Promise<UpstreamResult> {
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), init.timeoutMs ?? DEFAULT_TIMEOUT_MS);
  const headers: Record<string, string> = { Accept: "application/json", ...(init.headers ?? {}) };
  if (init.token) headers.Authorization = `Bearer ${init.token}`;
  const method = init.method ?? "GET";
  const started = Date.now();
  try {
    const res = await fetch(serviceUrl(service, servicePathWithQuery), {
      method,
      headers,
      body: init.body,
      signal: ctrl.signal,
      cache: "no-store",
    });
    const text = res.status === 204 ? "" : await res.text();
    if (res.status >= 500) {
      // Never the path (ids, query) or the body: the service, the outcome and the trace id.
      log.warn("bff: upstream 5xx", { upstream: service, method, status: res.status, duration_ms: Date.now() - started });
    }
    return { status: res.status, headers: res.headers, text };
  } catch (err) {
    if (err instanceof Error && err.name === "AbortError") {
      log.warn("bff: upstream timeout", { upstream: service, method, duration_ms: Date.now() - started });
      throw new UpstreamError(504, "timeout", `${service} timed out`);
    }
    log.warn("bff: upstream unreachable", { upstream: service, method, duration_ms: Date.now() - started });
    throw new UpstreamError(502, "upstream_unavailable", `${service} is unreachable`);
  } finally {
    clearTimeout(timer);
  }
}

/** JSON GET/POST helper for aggregates: non-2xx → UpstreamError with the service's code. */
export async function upstreamJson<T>(
  service: UpstreamService,
  servicePathWithQuery: string,
  init: { method?: string; token?: string; body?: unknown; timeoutMs?: number } = {},
): Promise<T> {
  const res = await upstreamRaw(service, servicePathWithQuery, {
    method: init.method,
    token: init.token,
    timeoutMs: init.timeoutMs,
    headers: init.body === undefined ? undefined : { "Content-Type": "application/json" },
    body: init.body === undefined ? undefined : JSON.stringify(init.body),
  });
  if (res.status < 200 || res.status >= 300) {
    let code = "http_error";
    let message = `${service} answered ${res.status}`;
    try {
      const b = JSON.parse(res.text) as { error?: string; message?: string };
      if (b.error) code = b.error;
      if (b.message) message = b.message;
    } catch {
      /* non-JSON error body */
    }
    throw new UpstreamError(res.status, code, message);
  }
  return (res.text ? JSON.parse(res.text) : null) as T;
}

/** Outcome of one part of an aggregate: never throws, so one slow service cannot blank a page. */
export type Part<T> = { ok: true; data: T } | { ok: false; status: number; code: string };

export async function part<T>(p: Promise<T>): Promise<Part<T>> {
  try {
    return { ok: true, data: await p };
  } catch (err) {
    if (err instanceof UpstreamError) return { ok: false, status: err.status, code: err.code };
    return { ok: false, status: 500, code: "internal_error" };
  }
}
