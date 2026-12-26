import { NextResponse } from "next/server";

import { opsEnv, SERVICES } from "@/server/config";
import { asOperator } from "@/server/forward";
import { currentSession } from "@/server/session";

/** Who is signed in, what they may do, and when the session ends. */
export async function GET() {
  const s = await currentSession();
  const res = await asOperator(`${SERVICES.identity.url}/ops/v1/me`, { method: "GET" });
  if (!res.ok) return res;
  return NextResponse.json(
    { env: opsEnv(), expires_at: s?.expiresAt, me: await res.json() },
    { headers: { "Cache-Control": "no-store" } },
  );
}
