import { NextResponse } from "next/server";

import { SERVICES } from "@/server/config";
import { asOperator } from "@/server/forward";
import { fail } from "@/server/session";

/** Liveness of every service, for operators who hold platform.health.read. */
export async function GET() {
  const me = await asOperator(`${SERVICES.identity.url}/ops/v1/me`, { method: "GET" });
  if (!me.ok) return me;
  const { permissions } = (await me.json()) as { permissions: { id: string }[] };
  if (!permissions.some((p) => p.id === "platform.health.read")) return fail(403, "permission_denied");
  const items = await Promise.all(
    Object.entries(SERVICES).map(async ([service, { url }]) => {
      const t0 = performance.now();
      try {
        const res = await fetch(`${url}/health/live`, { cache: "no-store", redirect: "error", signal: AbortSignal.timeout(2000) });
        return { service, status: res.ok ? "UP" : "ERROR", latency_ms: Math.round(performance.now() - t0) };
      } catch {
        return { service, status: "UNREACHABLE", latency_ms: null };
      }
    }),
  );
  return NextResponse.json({ checked_at: new Date().toISOString(), items }, { headers: { "Cache-Control": "no-store" } });
}
