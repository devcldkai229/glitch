import { getServerSession } from "next-auth";
import { NextResponse } from "next/server";

import { IdentityApiError } from "@/lib/api/errors";
import {
  fetchChannelTree,
  fetchCommunityHeader,
  fetchMyPermissions,
} from "@/lib/api/community-server";
import { resolveBatchProfiles } from "@/lib/api/identity-internal";
import { bffAuthOptions } from "@/lib/auth";
import {
  channelTreeToView,
  communityHeaderToAdminMeta,
  myPermissionsToBits,
} from "@/lib/community/mappers";
import type { WorkspaceHydrateResponse } from "@/lib/community/workspace-hydrate";

type RouteCtx = { params: Promise<{ idOrSlug: string }> };

export async function GET(_req: Request, ctx: RouteCtx) {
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

  const failed: string[] = [];

  let header;
  try {
    header = await fetchCommunityHeader(token, idOrSlug);
  } catch (err) {
    const e = err instanceof IdentityApiError ? err : null;
    return NextResponse.json(
      {
        error: e?.code ?? "upstream_error",
        message: e?.message ?? "Failed to load community",
        failed: ["header"],
      },
      { status: e?.status && e.status >= 400 ? e.status : 502 },
    );
  }

  const communityId = header.id;

  const [permsResult, treeResult] = await Promise.allSettled([
    fetchMyPermissions(token, communityId),
    fetchChannelTree(token, communityId),
  ]);

  if (permsResult.status === "rejected") {
    const e =
      permsResult.reason instanceof IdentityApiError ? permsResult.reason : null;
    return NextResponse.json(
      {
        error: e?.code ?? "upstream_error",
        message: e?.message ?? "Failed to load permissions",
        failed: ["permissions"],
      },
      { status: e?.status === 403 ? 403 : 502 },
    );
  }

  if (treeResult.status === "rejected") {
    failed.push("channels");
    return NextResponse.json(
      {
        error: "upstream_error",
        message: "Failed to load channel tree",
        failed,
      },
      { status: 502 },
    );
  }

  const perms = permsResult.value;
  const tree = treeResult.value;
  const { categories, channels } = channelTreeToView(tree, communityId);
  const meta = communityHeaderToAdminMeta(header);
  const permissions = myPermissionsToBits(perms);

  const profiles = await resolveBatchProfiles([header.owner_user_id]);
  const ownerProfile = profiles[header.owner_user_id] ?? null;

  const body: WorkspaceHydrateResponse = {
    nav: {
      id: header.id,
      slug: header.slug,
      name: header.name,
      description: header.description ?? "",
      visibility: meta.visibility,
      joinPolicy: meta.joinPolicy,
      memberCount: header.member_count,
      memberLimit: header.member_limit ?? null,
      ownerUserId: header.owner_user_id,
      version: header.version,
      state: header.state,
      isMember: header.is_member ?? false,
      isOwner: header.is_owner ?? false,
      lettermark: header.name.slice(0, 1).toUpperCase() || "?",
      topicKeys: header.topic_keys ?? [],
    },
    permissions,
    categories,
    channels,
    ownerProfile,
  };

  return NextResponse.json(body);
}
