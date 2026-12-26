import { NextResponse } from "next/server";

import { log, routeOf } from "./log";
import { clear, currentSession, dropToken, fail, SessionEnded, SID, tokenFor } from "./session";

/** Codes that mean the session itself is over, from Identity or a service's introspection. */
const ENDED = new Set(["session_inactive", "staff_inactive", "sub_mismatch"]);

async function ended() {
  await clear(SID);
  return fail(401, "session_inactive");
}

/** Run one upstream call as the signed-in operator. */
export async function asOperator(url: string, init: RequestInit, headers: Record<string, string> = {}): Promise<NextResponse> {
  const s = await currentSession();
  if (!s) return ended();
  try {
    const token = await tokenFor(s.handle);
    const res = await fetch(url, {
      ...init,
      headers: { ...headers, Authorization: `Bearer ${token}` },
      cache: "no-store",
      redirect: "error",
      signal: AbortSignal.timeout(20_000),
    });
    const text = await res.text();
    if (res.status >= 500) log.warn("ops: upstream failed", { method: init.method ?? "GET", route: routeOf(url), status: res.status });
    if (res.status === 401) {
      dropToken(s.handle);
      let code = "";
      try {
        code = (JSON.parse(text) as { error?: string }).error ?? "";
      } catch {}
      // Any other 401 is the service refusing this BFF's token: not the operator's session.
      if (ENDED.has(code)) return ended();
      log.error("ops: upstream refused the console's token", { route: routeOf(url), code });
      return fail(502, "upstream_refused");
    }
    const out: Record<string, string> = { "Content-Type": "application/json", "Cache-Control": "no-store" };
    const audit = res.headers.get("x-glitch-audit-id");
    if (audit) out["X-Glitch-Audit-Id"] = audit;
    if (!text) return NextResponse.json({ ok: res.ok }, { status: res.ok ? 200 : res.status, headers: out });
    if (!res.headers.get("content-type")?.includes("application/json")) {
      return fail(res.ok ? 502 : res.status, res.status === 404 ? "not_found" : "upstream_error");
    }
    return new NextResponse(text, { status: res.status, headers: out });
  } catch (e) {
    if (e instanceof SessionEnded) return ended();
    log.warn("ops: upstream unavailable", { method: init.method ?? "GET", route: routeOf(url), error: e instanceof Error ? e.name : "unknown" });
    return fail(503, "service_unavailable");
  }
}
