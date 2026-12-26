import { NextResponse, type NextRequest } from "next/server";

import { parseSession } from "@/server/paths";

/** Pages need a session cookie. This is navigation only: every service decides on its own. */
export function proxy(req: NextRequest) {
  const open = req.nextUrl.pathname === "/login" || req.nextUrl.pathname === "/accept-invite";
  if (open || parseSession(req.cookies.get("__Host-ops_sid")?.value)) return NextResponse.next();
  const url = new URL("/login", req.url);
  if (req.nextUrl.pathname !== "/") url.searchParams.set("next", req.nextUrl.pathname + req.nextUrl.search);
  return NextResponse.redirect(url);
}

export const config = { matcher: ["/((?!api/|_next/|favicon|icon).*)"] };
