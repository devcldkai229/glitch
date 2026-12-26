import { NextResponse, type NextRequest } from "next/server";

import { bffKey } from "@/server/config";
import { sameOrigin } from "@/server/paths";
import { clear, currentSession, dropToken, fail, getTicket, identityAuth, setSession, setTicket, SID, TICKET } from "@/server/session";

const str = (v: unknown, max: number) => (typeof v === "string" && v.length > 0 && v.length <= max ? v : null);
const ok = (body: object = { ok: true }) => NextResponse.json(body, { headers: { "Cache-Control": "no-store" } });

/** Identity's refusal, without anything but its code. */
async function refused(res: Response) {
  const b = (await res.json().catch(() => ({}))) as { error?: string };
  return fail(res.status >= 500 ? 503 : res.status, typeof b.error === "string" ? b.error : "refused");
}

export async function POST(req: NextRequest, ctx: { params: Promise<{ action: string }> }) {
  if (!sameOrigin(req.headers)) return fail(403, "bad_origin");
  if (!bffKey()) return fail(503, "ops_disabled");
  const raw = await req.text();
  if (raw.length > 4096) return fail(413, "too_large");
  let b: Record<string, unknown>;
  try {
    b = raw ? JSON.parse(raw) : {};
  } catch {
    return fail(400, "invalid_input");
  }
  if (typeof b !== "object" || b === null) return fail(400, "invalid_input");
  const { action } = await ctx.params;
  try {
    switch (action) {
      case "login": {
        const email = str(b.email, 320);
        const password = str(b.password, 512);
        if (!email || !password) return fail(400, "invalid_input");
        const res = await identityAuth("login", { email, password }, req.headers);
        if (!res.ok) return refused(res);
        const out = await res.json();
        await setTicket("mfa", out.mfa_ticket, out.expires_in);
        return ok();
      }
      case "verify": {
        const ticket = await getTicket("mfa");
        const code = str(b.code, 64);
        if (!ticket) return fail(401, "ticket_expired");
        if (!code) return fail(400, "invalid_input");
        const res =
          b.recovery === true
            ? await identityAuth("mfa/recovery/verify", { mfa_ticket: ticket, recovery_code: code }, req.headers)
            : await identityAuth("mfa/totp/verify", { mfa_ticket: ticket, code }, req.headers);
        if (!res.ok) return refused(res);
        const out = await res.json();
        await setSession(out.session, out.session_expires_at);
        await clear(TICKET);
        return ok();
      }
      case "step-up": {
        const s = await currentSession();
        const code = str(b.code, 64);
        if (!s) return fail(401, "session_inactive");
        if (!code) return fail(400, "invalid_input");
        const res = await identityAuth("step-up", { session: s.handle, code }, req.headers);
        dropToken(s.handle);
        if (!res.ok) return refused(res);
        return ok(await res.json());
      }
      case "logout": {
        const s = await currentSession();
        await clear(SID);
        await clear(TICKET);
        if (s) {
          dropToken(s.handle);
          await identityAuth("logout", { session: s.handle }, req.headers);
        }
        return ok();
      }
      case "invite": {
        const token = str(b.invite_token, 200);
        const password = str(b.password, 512);
        if (!token || !password) return fail(400, "invalid_input");
        const res = await identityAuth("invite/accept", { invite_token: token.trim(), password }, req.headers);
        if (!res.ok) return refused(res);
        const out = await res.json();
        await setTicket("enrol", out.enrolment_ticket, 1800);
        return ok({ totp_uri: out.totp_uri });
      }
      case "enrol": {
        const ticket = await getTicket("enrol");
        const code = str(b.code, 16);
        if (!ticket) return fail(401, "ticket_expired");
        if (!code) return fail(400, "invalid_input");
        const res = await identityAuth("mfa/totp/enrol", { enrolment_ticket: ticket, code }, req.headers);
        if (!res.ok) return refused(res);
        const out = await res.json();
        await clear(TICKET);
        return ok({ recovery_codes: out.recovery_codes });
      }
    }
    return fail(404, "not_found");
  } catch {
    return fail(503, "identity_unavailable");
  }
}
