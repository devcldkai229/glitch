import { identityAuthHeaders } from "@/lib/bff/identity-auth";
import type { IdentityTokens } from "@/lib/bff/issue-session";
import { readBoundedBody } from "@/lib/bff/request-guard";
import { identityUrl } from "@/lib/identity-url";

/**
 * Identity POST /auth/login for the BFF (web cookie login and mobile login
 * share it). Identity counts wrong passwords per client IP, forwarded with
 * the internal key by identityAuthHeaders. Never log the body.
 */

export type LoginFailure = "invalid_credentials" | "unconfirmed" | "rate_limited" | "unavailable" | "invalid_input";

export type LoginResult =
  | { ok: true; tokens: IdentityTokens }
  | { ok: false; reason: LoginFailure; status: number };

export function failureStatus(reason: LoginFailure): number {
  switch (reason) {
    case "unconfirmed":
      return 403;
    case "rate_limited":
      return 429;
    case "unavailable":
      return 503;
    case "invalid_input":
      return 400;
    default:
      return 401;
  }
}

function fail(reason: LoginFailure): LoginResult {
  return { ok: false, reason, status: failureStatus(reason) };
}

export function mapIdentityError(status: number, code: string | undefined): LoginFailure {
  if (code === "unconfirmed" || status === 403) return "unconfirmed";
  if (code === "rate_limited" || status === 429) return "rate_limited";
  if (code === "unavailable" || status === 503) return "unavailable";
  if (code === "invalid_input" || status === 400) return "invalid_input";
  return "invalid_credentials";
}

/** Auth bodies are tiny; anything larger is refused before parsing. */
export const MAX_AUTH_BODY_BYTES = 4096;

/** Parses a small JSON object body; null when too large or malformed. */
export async function readSmallJson<T extends object>(req: Request): Promise<Partial<T> | null> {
  try {
    const raw = await readBoundedBody(req, MAX_AUTH_BODY_BYTES);
    if (!raw) return null;
    const v: unknown = JSON.parse(raw);
    return v !== null && typeof v === "object" && !Array.isArray(v) ? (v as Partial<T>) : null;
  } catch {
    // BodyTooLarge or invalid JSON.
    return null;
  }
}

/** Reads `{ email, password }` from a JSON body; null when malformed or too large. */
export async function readCredentials(req: Request): Promise<{ email: string; password: string } | null> {
  const body = await readSmallJson<{ email: unknown; password: unknown }>(req);
  if (!body) return null;
  const email = typeof body.email === "string" ? body.email.trim().toLowerCase() : "";
  const password = typeof body.password === "string" ? body.password : "";
  if (!email || !password) return null;
  return { email, password };
}

export async function identityPasswordLogin(incoming: Headers, email: string, password: string): Promise<LoginResult> {
  let idRes: Response;
  try {
    idRes = await fetch(identityUrl("/auth/login"), {
      method: "POST",
      headers: identityAuthHeaders(incoming),
      body: JSON.stringify({ email, password }),
      signal: AbortSignal.timeout(15_000),
    });
  } catch {
    return fail("unavailable");
  }

  let payload: { error?: string; access_token?: string; refresh_token?: string; expires_in?: number } = {};
  try {
    payload = (await idRes.json()) as typeof payload;
  } catch {
    /* ignore */
  }

  if (!idRes.ok) return fail(mapIdentityError(idRes.status, payload.error));
  if (!payload.access_token || !payload.refresh_token) return fail("unavailable");
  return {
    ok: true,
    tokens: { access_token: payload.access_token, refresh_token: payload.refresh_token, expires_in: payload.expires_in },
  };
}
