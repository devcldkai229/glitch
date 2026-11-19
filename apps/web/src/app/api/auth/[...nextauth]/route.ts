import NextAuth from "next-auth";

import { authOptions } from "@/lib/auth";
import { stripBrowserSession } from "@/lib/bff/session-shape";

const handler = NextAuth(authOptions);

type Ctx = { params: Promise<{ nextauth: string[] }> };

/**
 * The browser reads its session from GET /api/auth/session. Server code
 * (BFF routes) reads the same session through getServerSession, which needs
 * the access token; the browser does not: every API call goes through the
 * BFF, which attaches the token server-side. So the token is removed from the
 * browser copy here, keeping Set-Cookie (silent refresh) intact.
 */
async function GET(req: Request, ctx: Ctx): Promise<Response> {
  const res: Response = await handler(req, ctx);
  if (!new URL(req.url).pathname.endsWith("/session") || !res.ok) return res;
  const text = await res.text();
  const headers = new Headers(res.headers);
  headers.delete("content-length");
  return new Response(stripBrowserSession(text), { status: res.status, headers });
}

export { GET, handler as POST };
