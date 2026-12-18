/**
 * The one fetch wrapper for the BFF (contracts/mobile-session.md).
 *
 * - Sends the session in X-Glitch-Mobile-Session with credentials "omit", so
 *   no BFF cookie ever lands in the OS cookie jar.
 * - Refreshes the session ahead of expiry (6 minutes, like the web) and once
 *   on a 401, single-flight; a refused refresh signs the user out.
 * - Every call has a timeout; errors carry the BFF's `error` code only.
 */
import { BFF_URL, USER_AGENT } from "./config";
import { singleFlight } from "./single-flight";
import { clearSession, currentSession, fromResponse, saveSession, type SessionResponse } from "./session";

export const SESSION_HEADER = "X-Glitch-Mobile-Session";
const REFRESH_AHEAD_MS = 6 * 60_000;
const TIMEOUT_MS = 15_000;

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly body?: Record<string, unknown>,
  ) {
    super(code);
  }
}

type Opts = {
  body?: unknown;
  query?: Record<string, string | number | undefined>;
  ifMatch?: number;
  /** No session header (sign-in routes). */
  anonymous?: boolean;
  signal?: AbortSignal;
  /** Extra request headers (e.g. Idempotency-Key). */
  headers?: Record<string, string>;
};

function url(path: string, query?: Opts["query"]): string {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(query ?? {})) if (v !== undefined && v !== "") qs.set(k, String(v));
  const s = qs.toString();
  return `${BFF_URL}${path}${s ? `?${s}` : ""}`;
}

/** A signal that aborts after TIMEOUT_MS or with `outer` (no AbortSignal.any on every engine). */
function timeoutSignal(outer?: AbortSignal): { signal: AbortSignal; done: () => void } {
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), TIMEOUT_MS);
  const onOuter = () => ctrl.abort();
  if (outer) {
    if (outer.aborted) ctrl.abort();
    else outer.addEventListener("abort", onOuter);
  }
  return {
    signal: ctrl.signal,
    done: () => {
      clearTimeout(timer);
      outer?.removeEventListener("abort", onOuter);
    },
  };
}

async function rawFetch(method: string, path: string, opts: Opts = {}): Promise<Response> {
  const headers: Record<string, string> = { ...opts.headers, Accept: "application/json", "User-Agent": USER_AGENT };
  if (opts.body !== undefined) headers["Content-Type"] = "application/json";
  if (opts.ifMatch !== undefined) headers["If-Match"] = `"${opts.ifMatch}"`;
  const s = currentSession();
  if (!opts.anonymous && s) headers[SESSION_HEADER] = s.session;
  const t = timeoutSignal(opts.signal);
  try {
    return await fetch(url(path, opts.query), {
      method,
      headers,
      body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
      credentials: "omit",
      signal: t.signal,
    });
  } finally {
    t.done();
  }
}

/** "ok", "signed-out" (refresh refused: the session is gone) or "retry" (keep it). */
export const refreshSession = singleFlight(async (): Promise<"ok" | "signed-out" | "retry"> => {
  if (!currentSession()) return "signed-out";
  let res: Response;
  try {
    res = await rawFetch("POST", "/api/mobile/session/refresh");
  } catch {
    return "retry";
  }
  if (res.status === 401) {
    await clearSession();
    return "signed-out";
  }
  if (!res.ok) return "retry";
  await saveSession(fromResponse((await res.json()) as SessionResponse));
  return "ok";
});

async function parse<T>(res: Response): Promise<T> {
  if (res.status === 204) return undefined as T;
  let data: unknown = null;
  try {
    data = await res.json();
  } catch {
    /* empty body */
  }
  if (!res.ok) {
    const e = (data ?? {}) as Record<string, unknown>;
    const code = typeof e.error === "string" ? e.error : typeof e.reason === "string" ? e.reason : "http_error";
    throw new ApiError(res.status, code, e);
  }
  return data as T;
}

/** Calls a BFF route as the signed-in user. */
export async function api<T>(method: string, path: string, opts: Opts = {}): Promise<T> {
  const s = currentSession();
  if (!opts.anonymous && s && s.expiresAt - Date.now() < REFRESH_AHEAD_MS) await refreshSession();
  let res: Response;
  try {
    res = await rawFetch(method, path, opts);
    if (res.status === 401 && !opts.anonymous && currentSession()) {
      if ((await refreshSession()) === "ok") res = await rawFetch(method, path, opts);
    }
  } catch (err) {
    if (err instanceof ApiError) throw err;
    throw new ApiError(0, "network_error");
  }
  return parse<T>(res);
}

/** Signs in through a session-issuing route and stores the session. */
export async function signInWith(path: string, body: unknown): Promise<void> {
  let res: Response;
  try {
    res = await rawFetch("POST", path, { body, anonymous: true });
  } catch {
    throw new ApiError(0, "network_error");
  }
  const out = await parse<SessionResponse>(res);
  await saveSession(fromResponse(out));
}

/** Ends the session at Identity (best effort) and forgets it locally. */
export async function signOut(): Promise<void> {
  if (currentSession()) await rawFetch("POST", "/api/mobile/session/logout").catch(() => undefined);
  await clearSession();
}

/** Headers for an image fetched through the BFF (uploaded avatars). */
export function sessionHeaders(): Record<string, string> {
  const s = currentSession();
  return s ? { [SESSION_HEADER]: s.session, "User-Agent": USER_AGENT } : {};
}

export { BFF_URL };
