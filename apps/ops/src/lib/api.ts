"use client";

import { useInfiniteQuery, useQuery } from "@tanstack/react-query";

export type Row = Record<string, unknown>;

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
  ) {
    super(code);
  }
}

/** The session is over: back to sign-in, keeping the page to return to. */
export function toLogin(reason: string) {
  const { pathname, search } = window.location;
  if (pathname === "/login") return;
  window.location.assign(`/login?reason=${reason}&next=${encodeURIComponent(pathname + search)}`);
}

export async function call<T = Row>(url: string, init: RequestInit = {}): Promise<{ body: T; auditId: string | null }> {
  let res: Response;
  try {
    res = await fetch(url, { ...init, headers: { "Content-Type": "application/json", "X-Ops-Request": "1", ...init.headers }, cache: "no-store" });
  } catch {
    throw new ApiError(0, "offline");
  }
  const body = (await res.json().catch(() => ({}))) as T & { error?: string };
  if (!res.ok) {
    const code = body.error ?? "error";
    if (res.status === 401 && code === "session_inactive") toLogin("ended");
    throw new ApiError(res.status, code);
  }
  return { body, auditId: res.headers.get("x-glitch-audit-id") };
}

export const post = <T = Row>(url: string, body: unknown) => call<T>(url, { method: "POST", body: JSON.stringify(body) });

export type ActContext = { reason: string; note?: string; caseId?: string; approvalId?: string; key: string; version?: number };

/** One operator write, with the headers every service checks. */
export function act(service: string, method: string, path: string, body: unknown, ctx: ActContext) {
  const headers: Record<string, string> = { "X-Glitch-Ops-Reason": ctx.reason, "Idempotency-Key": ctx.key };
  if (ctx.note) headers["X-Glitch-Ops-Note"] = encodeURIComponent(ctx.note);
  if (ctx.caseId) headers["X-Glitch-Case-Id"] = ctx.caseId;
  if (ctx.approvalId) headers["X-Glitch-Approval-Id"] = ctx.approvalId;
  if (ctx.version !== undefined) headers["If-Match"] = String(ctx.version);
  return call(`/api/ops/${service}/${path}`, { method, headers, body: method === "DELETE" ? undefined : JSON.stringify(body ?? {}) });
}

// Polling stops when nobody is at the keyboard, so an idle session does end.
let lastActive = typeof window === "undefined" ? 0 : Date.now();
export const markActive = () => {
  lastActive = Date.now();
};
export const idleFor = () => Date.now() - lastActive;
const poll = (ms?: number) => (ms ? () => (idleFor() < 120_000 ? ms : false) : false);

type Opts = { enabled?: boolean; every?: number };

export function useOps<T = Row>(service: string, path: string, { enabled = true, every }: Opts = {}) {
  return useQuery<T, ApiError>({
    queryKey: ["ops", service, path],
    queryFn: async () => (await call<T>(`/api/ops/${service}/${path}`)).body,
    enabled,
    refetchInterval: poll(every),
  });
}

export type PageBody = { items: Row[]; next_cursor?: string | null };

export function useOpsList(service: string, path: string, { enabled = true, every }: Opts = {}) {
  return useInfiniteQuery<PageBody, ApiError, { pages: PageBody[] }, string[], string>({
    queryKey: ["ops", service, path, "list"],
    initialPageParam: "",
    queryFn: async ({ pageParam }) => {
      const q = pageParam ? `${path.includes("?") ? "&" : "?"}cursor=${pageParam}` : "";
      return (await call<PageBody>(`/api/ops/${service}/${path}${q}`)).body;
    },
    getNextPageParam: (last) => last.next_cursor || undefined,
    enabled,
    refetchInterval: poll(every),
  });
}
