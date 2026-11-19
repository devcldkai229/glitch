import { privateJson, requireToken } from "@/lib/bff/session";
import { part, upstreamJson, type Part } from "@/lib/bff/upstream";

/**
 * GET /api/bff/profile — the profile/settings snapshot in one request
 * (replaces five browser calls per profile page): me, interests, preferences,
 * blocks and sessions from Identity, fetched in parallel. A failed optional
 * part is null with an `errors` entry; a failed `me` is the page error.
 */
export async function GET(): Promise<Response> {
  const auth = await requireToken();
  if ("response" in auth) return auth.response;
  const t = { token: auth.token, timeoutMs: 6_000 };

  // The signed avatar URL depends only on `me`: chain it on that call so it
  // overlaps the other four instead of adding a round trip.
  const meCall = upstreamJson<{ avatar_kind?: string; avatar_object_key?: string | null }>("identity", "/me", t);
  const avatarCall = meCall.then((m) =>
    m.avatar_kind === "OBJECT" && m.avatar_object_key
      ? upstreamJson<{ url: string }>("identity", "/me/avatar/access", t).then((a) => a.url).catch(() => null)
      : null,
  );
  const [me, interests, preferences, blocks, sessions, avatar] = await Promise.all([
    part(meCall),
    part(upstreamJson("identity", "/me/interests", t)),
    part(upstreamJson("identity", "/me/preferences", t)),
    part(upstreamJson("identity", "/me/blocks?limit=50", t)),
    part(upstreamJson("identity", "/me/sessions?limit=20", t)),
    avatarCall.catch(() => null),
  ]);
  if (!me.ok) {
    return privateJson({ error: me.code, message: "Profile unavailable" }, me.status >= 400 ? me.status : 502);
  }
  const errors: Record<string, string> = {};
  const opt = (key: string, p: Part<unknown>) => {
    if (p.ok) return p.data;
    errors[key] = p.code;
    return null;
  };
  return privateJson({
    me: me.data,
    interests: opt("interests", interests),
    preferences: opt("preferences", preferences),
    blocks: opt("blocks", blocks),
    sessions: opt("sessions", sessions),
    avatarUrl: avatar,
    errors,
  });
}
