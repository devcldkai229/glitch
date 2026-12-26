import { createHash } from "node:crypto";
import { cookies } from "next/headers";
import { NextResponse } from "next/server";

import { bffKey, SERVICES, trustProxy } from "./config";
import { parseSession } from "./paths";

export const SID = "__Host-ops_sid";
/** The MFA or enrolment ticket between two steps of a sign-in. */
export const TICKET = "__Host-ops_ticket";

const cookie = { httpOnly: true, secure: true, sameSite: "strict", path: "/" } as const;

export async function setSession(handle: string, expiresAt: string) {
  const unix = Math.floor(Date.parse(expiresAt) / 1000);
  (await cookies()).set(SID, `${handle}.${unix}`, { ...cookie, maxAge: Math.max(0, unix - Math.floor(Date.now() / 1000)) });
}

export async function setTicket(kind: "mfa" | "enrol", ticket: string, maxAge: number) {
  (await cookies()).set(TICKET, `${kind}:${ticket}`, { ...cookie, maxAge });
}

export async function getTicket(kind: "mfa" | "enrol") {
  const v = (await cookies()).get(TICKET)?.value ?? "";
  return v.startsWith(`${kind}:`) ? v.slice(kind.length + 1) : null;
}

export async function clear(name: string) {
  (await cookies()).set(name, "", { ...cookie, maxAge: 0 });
}

export const currentSession = async () => parseSession((await cookies()).get(SID)?.value);

export const fail = (status: number, error: string, message = error) =>
  NextResponse.json({ error, message }, { status, headers: { "Cache-Control": "no-store" } });

/** POST to Identity's /ops/auth/*, with the key only this BFF holds. */
export async function identityAuth(path: string, body: unknown, h?: Headers): Promise<Response> {
  const headers: Record<string, string> = { "Content-Type": "application/json", "X-Glitch-Internal-Key": bffKey() };
  if (h) {
    headers["X-Glitch-Client-UA"] = (h.get("user-agent") ?? "").slice(0, 300);
    const ip = trustProxy() ? h.get("x-forwarded-for")?.split(",").at(-1)?.trim() : undefined;
    if (ip) headers["X-Glitch-Client-IP"] = ip;
  }
  return fetch(`${SERVICES.identity.url}/ops/auth/${path}`, {
    method: "POST",
    headers,
    body: JSON.stringify(body),
    cache: "no-store",
    redirect: "error",
    signal: AbortSignal.timeout(10_000),
  });
}

// Ops tokens live in this process only, keyed by a hash of the session handle.
type Entry = { token: string; until: number };
const g = globalThis as unknown as { __opsTokens?: Map<string, Entry>; __opsMints?: Map<string, Promise<string>> };
const tokens = (g.__opsTokens ??= new Map<string, Entry>());
const mints = (g.__opsMints ??= new Map<string, Promise<string>>());
const keyOf = (handle: string) => createHash("sha256").update(handle).digest("hex");

export class SessionEnded extends Error {}

export function dropToken(handle: string) {
  tokens.delete(keyOf(handle));
  mints.delete(keyOf(handle));
}

/** The ops token of a session, minted at most once at a time. */
export async function tokenFor(handle: string): Promise<string> {
  const key = keyOf(handle);
  const hit = tokens.get(key);
  if (hit && hit.until > Date.now()) return hit.token;
  const running = mints.get(key);
  if (running) return running;
  const fetchToken = async (current: () => Promise<string>): Promise<string> => {
    const res = await identityAuth("token", { session: handle });
    if (res.status === 401) throw new SessionEnded();
    if (!res.ok) throw new Error(`token: ${res.status}`);
    const out = (await res.json()) as { access_token: string; expires_in: number };
    const now = Date.now();
    for (const [k, v] of tokens) if (v.until <= now) tokens.delete(k);
    // Dropped meanwhile (step-up, logout): use it once, do not keep it.
    if (mints.get(key) === current()) tokens.set(key, { token: out.access_token, until: now + (out.expires_in - 30) * 1000 });
    return out.access_token;
  };
  const mint: Promise<string> = fetchToken(() => mint);
  mints.set(key, mint);
  try {
    return await mint;
  } finally {
    if (mints.get(key) === mint) mints.delete(key);
  }
}
