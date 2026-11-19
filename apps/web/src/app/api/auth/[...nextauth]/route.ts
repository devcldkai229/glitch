import NextAuth from "next-auth";

import { authOptions } from "@/lib/auth";
import { stripBrowserSession } from "@/lib/bff/session-shape";

const handler = NextAuth(authOptions);

type Ctx = { params: Promise<{ nextauth: string[] }> };

/**
 * The browser reads its session from /api/auth/session: GET, and POST for
 * useSession().update(). Server code (BFF routes) reads the same session
 * through getServerSession, which needs the access token; the browser does
 * not, since every API call goes through the BFF. So the token is removed
 * from the browser copy on both methods, keeping Set-Cookie intact.
 */
async function stripped(req: Request, ctx: Ctx): Promise<Response> {
  const res: Response = await handler(req, ctx);
  if (!new URL(req.url).pathname.endsWith("/session") || !res.ok) return res;
  const text = await res.text();
  const headers = new Headers(res.headers);
  headers.delete("content-length");
  return new Response(stripBrowserSession(text), { status: res.status, headers });
}

export { stripped as GET, stripped as POST };
