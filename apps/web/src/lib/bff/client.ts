"use client";

import { signIn } from "next-auth/react";

import { renewSession } from "./renew-session";

/**
 * Browser fetch for same-origin BFF routes. The session cookie authenticates;
 * no token is ever attached here. A 401 first renews the session cookie
 * (the access token may just have expired) and retries once; a second 401
 * sends the user to /login.
 */

export class BffError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    /** Other fields of the error body ({feature, limit}, {field}, an attempt…). */
    readonly details: Record<string, unknown> = {},
  ) {
    super(message);
    this.name = "BffError";
  }
}

function toLogin() {
  if (typeof window === "undefined") return;
  // NextAuth's sign-in page (/login) with a return path; a full navigation
  // that drops every cached query of the expired session.
  void signIn(undefined, { callbackUrl: window.location.pathname + window.location.search });
}

export async function bffFetch<T>(
  path: string,
  init: { method?: string; body?: unknown; headers?: Record<string, string>; signal?: AbortSignal } = {},
): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json", ...(init.headers ?? {}) };
  if (init.body !== undefined) headers["Content-Type"] = "application/json";
  const send = () =>
    fetch(path, {
      method: init.method ?? "GET",
      headers,
      body: init.body === undefined ? undefined : JSON.stringify(init.body),
      credentials: "same-origin",
      cache: "no-store",
      signal: init.signal,
    });
  let res = await send();
  if (res.status === 401 && (await renewSession())) {
    res = await send();
  }
  if (res.status === 401) {
    toLogin();
    throw new BffError(401, "unauthorized", "Sign in required");
  }
  if (!res.ok) {
    let code = "http_error";
    let message = "Something went wrong";
    let details: Record<string, unknown> = {};
    try {
      const b = (await res.json()) as { error?: string; message?: string } & Record<string, unknown>;
      code = b.error ?? code;
      message = b.message ?? message;
      details = b;
    } catch {
      /* non-JSON */
    }
    throw new BffError(res.status, code, message, details);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}
