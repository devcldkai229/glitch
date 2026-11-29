import { resolveBatchProfiles } from "@/lib/api/identity-internal";
import { privateJson, requireToken } from "@/lib/bff/session";
import { upstreamJson, UpstreamError } from "@/lib/bff/upstream";
import { glintQuery, matchGlintRead } from "@/lib/glints/bff-paths";

/**
 * GET /api/bff/glints/{...path} (GL-ADR-038): one Publishing read plus the
 * names a card needs, fetched in parallel after it: author / commenter
 * profiles (Identity resolve-batch), and the community and channel names of
 * the Glints' origins as the *viewer* can see them (Community, with the
 * viewer's token, so a name the viewer may not read is simply missing).
 * Publishing already decided which Glints the viewer may see; a failing
 * name lookup only drops labels.
 */

type RouteCtx = { params: Promise<{ path: string[] }> };

type GlintLite = { author_user_id: string; community_id: string | null; channel_id: string | null; parent?: GlintLite | null };

/** Glints plus the parents they embed (a parent never embeds its own parent). */
function withParents(gs: GlintLite[]): GlintLite[] {
  return gs.flatMap((g) => (g.parent ? [g, g.parent] : [g]));
}

const NAME_TIMEOUT = 3_000;
const MAX_LOOKUPS = 20;

async function names(token: string, input: GlintLite[], extraUsers: string[] = []) {
  const glints = withParents(input);
  const communities = [...new Set(glints.map((g) => g.community_id).filter((v): v is string => Boolean(v)))].slice(0, MAX_LOOKUPS);
  const channels = [...new Set(glints.map((g) => g.channel_id).filter((v): v is string => Boolean(v)))].slice(0, MAX_LOOKUPS);
  const [profiles, cs, chs] = await Promise.all([
    resolveBatchProfiles([...glints.map((g) => g.author_user_id), ...extraUsers], { timeoutMs: NAME_TIMEOUT }),
    Promise.all(
      communities.map((id) =>
        upstreamJson<{ id: string; name: string; slug: string }>("community", `/v1/communities/${id}`, { token, timeoutMs: NAME_TIMEOUT })
          .then((c) => [id, { name: c.name, slug: c.slug }] as const)
          .catch(() => null),
      ),
    ),
    Promise.all(
      channels.map((id) =>
        upstreamJson<{ name: string }>("community", `/v1/channels/${id}`, { token, timeoutMs: NAME_TIMEOUT })
          .then((c) => [id, { name: c.name }] as const)
          .catch(() => null),
      ),
    ),
  ]);
  return {
    profiles,
    communities: Object.fromEntries(cs.filter((x) => x !== null)),
    channels: Object.fromEntries(chs.filter((x) => x !== null)),
  };
}

export async function GET(req: Request, ctx: RouteCtx): Promise<Response> {
  const auth = await requireToken();
  if ("response" in auth) return auth.response;
  const { path } = await ctx.params;
  const joined = (path ?? []).join("/");
  const kind = matchGlintRead(joined);
  if (!kind) return privateJson({ error: "not_found", message: "Unknown route" }, 404);
  const upstreamPath = `/v1/${joined}${glintQuery(new URL(req.url).searchParams)}`;
  let body: Record<string, unknown>;
  try {
    body = await upstreamJson<Record<string, unknown>>("publishing", upstreamPath, { token: auth.token, timeoutMs: 8_000 });
  } catch (err) {
    const e = err instanceof UpstreamError ? err : new UpstreamError(502, "upstream_error", "Glints unavailable");
    return privateJson({ error: e.code, message: e.message }, e.status >= 400 && e.status < 600 ? e.status : 502);
  }
  if (kind === "comments") {
    const items = (body.items as Array<{ author_user_id: string }> | undefined) ?? [];
    const profiles = await resolveBatchProfiles(items.map((c) => c.author_user_id), { timeoutMs: NAME_TIMEOUT });
    return privateJson({ ...body, profiles });
  }
  if (kind === "collections") {
    const lists = ["items", "owned", "joined", "invites"].flatMap((k) => (body[k] as Array<{ owner_user_id: string }> | undefined) ?? []);
    const profiles = await resolveBatchProfiles(lists.map((c) => c.owner_user_id), { timeoutMs: NAME_TIMEOUT });
    return privateJson({ ...body, profiles });
  }
  if (kind === "collection") {
    const items = (body.items as Array<{ glint: GlintLite }> | undefined) ?? [];
    const people = (body.contributors as Array<{ user_id: string }> | undefined) ?? [];
    const refs = await names(auth.token, items.map((i) => i.glint), [String(body.owner_user_id), ...people.map((p) => p.user_id)]);
    return privateJson({ ...body, ...refs });
  }
  if (kind === "detail") {
    const refs = await names(auth.token, [body as unknown as GlintLite]);
    return privateJson({ glint: body, ...refs });
  }
  const all = [...((body.pinned as GlintLite[] | undefined) ?? []), ...((body.items as GlintLite[] | undefined) ?? [])];
  const refs = await names(auth.token, all);
  return privateJson({ ...body, ...refs });
}
