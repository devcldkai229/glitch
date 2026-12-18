import { getServerSession } from "next-auth";
import { NextResponse } from "next/server";

import { IdentityApiError } from "@/lib/api/errors";
import {
  fetchCommunityHeader,
  fetchMembers,
} from "@/lib/api/community-server";
import { resolveBatchProfiles } from "@/lib/api/identity-internal";
import { bffAuthOptions } from "@/lib/auth";
import { memberListItemToView } from "@/lib/community/mappers";
import type { WorkspaceMembersResponse } from "@/lib/community/workspace-hydrate";

type RouteCtx = { params: Promise<{ idOrSlug: string }> };

export async function GET(req: Request, ctx: RouteCtx) {
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token) {
    return NextResponse.json(
      { error: "unauthorized", message: "Sign in required" },
      { status: 401 },
    );
  }

  const { idOrSlug: raw } = await ctx.params;
  const idOrSlug = decodeURIComponent(raw ?? "").trim();
  if (!idOrSlug) {
    return NextResponse.json(
      { error: "invalid_input", message: "idOrSlug required" },
      { status: 400 },
    );
  }

  const url = new URL(req.url);
  const limitRaw = url.searchParams.get("limit");
  const cursor = url.searchParams.get("cursor") ?? undefined;
  const limit = limitRaw ? Number.parseInt(limitRaw, 10) : 50;

  let header;
  try {
    header = await fetchCommunityHeader(token, idOrSlug);
  } catch (err) {
    const e = err instanceof IdentityApiError ? err : null;
    return NextResponse.json(
      {
        error: e?.code ?? "upstream_error",
        message: e?.message ?? "Failed to load community",
      },
      { status: e?.status && e.status >= 400 ? e.status : 502 },
    );
  }

  let page;
  try {
    page = await fetchMembers(token, header.id, {
      limit: Number.isFinite(limit) && limit > 0 ? limit : 50,
      cursor,
    });
  } catch (err) {
    const e = err instanceof IdentityApiError ? err : null;
    return NextResponse.json(
      {
        error: e?.code ?? "upstream_error",
        message: e?.message ?? "Failed to list members",
      },
      { status: e?.status && e.status >= 400 ? e.status : 502 },
    );
  }

  const userIds = page.items.map((it) => it.user_id);
  const profiles = await resolveBatchProfiles(userIds);

  const items = page.items.map((it) => {
    const view = memberListItemToView(it, header.id, {
      profiles,
      ownerUserId: header.owner_user_id,
      status: "ACTIVE",
    });
    return {
      id: view.id,
      displayName: view.displayName,
      handle: view.handle,
      lettermark: view.lettermark,
      avatarSeed: view.avatarSeed ?? null,
      nickname: view.nickname,
      joinedAt: view.joinedAt,
      roleIds: view.roleIds,
      mutedUntil: view.mutedUntil,
      isOwner: view.isOwner,
      status: "ACTIVE" as const,
    };
  });

  const body: WorkspaceMembersResponse = {
    communityId: header.id,
    items,
    nextCursor: page.next_cursor ?? null,
  };

  return NextResponse.json(body);
}
