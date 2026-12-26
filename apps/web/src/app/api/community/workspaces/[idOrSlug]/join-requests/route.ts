import { getServerSession } from "next-auth";
import { NextResponse } from "next/server";

import { IdentityApiError } from "@/lib/api/errors";
import { fetchCommunityHeader, fetchJoinRequests } from "@/lib/api/community-server";
import { resolveBatchProfiles } from "@/lib/api/identity-internal";
import { bffAuthOptions } from "@/lib/auth";
import { joinRequestItemToView } from "@/lib/community/mappers";

type RouteCtx = { params: Promise<{ idOrSlug: string }> };

/**
 * Pending join requests with the requesters' names. Community authorizes the
 * list (owner / MANAGE_MEMBERS); names are resolved here, server-side, only for
 * the users it returned — the same pattern as the members route.
 */
export async function GET(req: Request, ctx: RouteCtx) {
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token) {
    return NextResponse.json({ error: "unauthorized", message: "Sign in required" }, { status: 401 });
  }
  const { idOrSlug: raw } = await ctx.params;
  const idOrSlug = decodeURIComponent(raw ?? "").trim();
  if (!idOrSlug) {
    return NextResponse.json({ error: "invalid_input", message: "idOrSlug required" }, { status: 400 });
  }
  const url = new URL(req.url);
  const limit = Math.min(Math.max(Number.parseInt(url.searchParams.get("limit") ?? "50", 10) || 50, 1), 50);
  const cursor = url.searchParams.get("cursor") ?? undefined;

  try {
    const header = await fetchCommunityHeader(token, idOrSlug);
    const page = await fetchJoinRequests(token, header.id, { limit, cursor });
    const profiles = await resolveBatchProfiles(page.items.map((it) => it.user_id));
    return NextResponse.json({
      items: page.items.map((it) => {
        const view = joinRequestItemToView(it, header.id, profiles);
        return { ...view, avatarSeed: profiles[it.user_id]?.avatarSeed ?? null };
      }),
      next_cursor: page.next_cursor ?? null,
    });
  } catch (err) {
    const e = err instanceof IdentityApiError ? err : null;
    return NextResponse.json(
      { error: e?.code ?? "upstream_error", message: e?.message ?? "Failed to list join requests" },
      { status: e?.status && e.status >= 400 ? e.status : 502 },
    );
  }
}
