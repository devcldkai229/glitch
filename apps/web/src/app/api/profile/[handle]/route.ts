import { getServerSession } from "next-auth";
import { NextResponse } from "next/server";

import { fetchMemberCard, fetchMyCommunities } from "@/lib/api/community-server";
import type { MeProfile } from "@/lib/api/identity-types";
import { bffAuthOptions } from "@/lib/auth";
import { avatarRef } from "@/lib/profile/avatar-ref";
import { identityUrl } from "@/lib/identity-url";

type RouteCtx = { params: Promise<{ handle: string }> };

export type ProfileCardResponse = {
  id: string;
  handle: string;
  displayName: string;
  bio: string | null;
  avatarSeed: string | null;
  memberSince: string;
  /** Communities both the viewer and this user belong to (Community decides). */
  mutual: { id: string; slug: string; name: string; joinedAt: string | null }[];
  mutualChecked: number;
  /** PRIVATE profile and the viewer is not a friend: only the basics are known. */
  restricted: boolean;
};

const MAX_MUTUAL_CHECKS = 30;

/**
 * Profile card for another user: Identity applies profile visibility (a private
 * profile is full for its owner and friends, otherwise "restricted": avatar,
 * name and handle only, GL-ADR-031); only display-safe fields are returned (no
 * locale, timezone or last-seen). Mutual communities are computed by asking
 * Community, per community the viewer belongs to, whether the user is an ACTIVE
 * member there — Community authorizes each lookup.
 */
export async function GET(_req: Request, ctx: RouteCtx) {
  const session = await getServerSession(bffAuthOptions);
  const token = session?.accessToken;
  if (!token) return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  const { handle: raw } = await ctx.params;
  const handle = decodeURIComponent(raw ?? "").trim().replace(/^@/, "");
  if (!/^[A-Za-z0-9_]{3,32}$/.test(handle)) {
    return NextResponse.json({ error: "invalid_input" }, { status: 400 });
  }

  const res = await fetch(identityUrl(`/users/by-handle/${encodeURIComponent(handle)}`), {
    headers: { Accept: "application/json", Authorization: `Bearer ${token}` },
    cache: "no-store",
    signal: AbortSignal.timeout(8_000),
  }).catch(() => null);
  if (!res) return NextResponse.json({ error: "upstream_error" }, { status: 502 });
  if (res.status === 404) return NextResponse.json({ error: "not_found" }, { status: 404 });
  if (!res.ok) return NextResponse.json({ error: "upstream_error" }, { status: 502 });
  const p = (await res.json()) as MeProfile & { restricted?: boolean };
  const restricted = p.restricted === true;

  let mutual: ProfileCardResponse["mutual"] = [];
  let checked = 0;
  // A locked profile shares nothing more, not even which communities they are in.
  if (!restricted) try {
    const mine = (await fetchMyCommunities(token, 50)).items.slice(0, MAX_MUTUAL_CHECKS);
    checked = mine.length;
    const cards = await Promise.allSettled(mine.map((c) => fetchMemberCard(token, c.id, p.id)));
    mutual = mine.flatMap((c, i) => {
      const r = cards[i];
      return r.status === "fulfilled" && r.value.status === "ACTIVE"
        ? [{ id: c.id, slug: c.slug, name: c.name, joinedAt: r.value.joined_at }]
        : [];
    });
  } catch {
    // Mutual communities are a nicety: the card still renders without them.
  }

  const body: ProfileCardResponse = {
    id: p.id,
    handle: p.handle,
    displayName: p.display_name,
    bio: restricted ? null : (p.bio ?? null),
    avatarSeed: avatarRef(p),
    memberSince: p.created_at,
    mutual,
    mutualChecked: checked,
    restricted,
  };
  return NextResponse.json(body);
}
