import { resolveBatchProfiles } from "@/lib/api/identity-internal";
import { privateJson, requireToken } from "@/lib/bff/session";
import { upstreamJson, UpstreamError } from "@/lib/bff/upstream";

/**
 * GET /api/bff/live/{...path} (GL-ADR-040): one Broadcast Control read plus
 * the host names and community names a card needs (Community with the
 * viewer's token: a name the viewer may not read is simply missing).
 * Broadcast Control already decided which broadcasts the viewer may see.
 */

type RouteCtx = { params: Promise<{ path: string[] }> };
type Lite = { host_user_id: string; community_id: string | null };

const UUID = "[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}";
const READS: Array<{ re: RegExp; kind: "list" | "detail" }> = [
  { re: /^broadcasts\/live$/, kind: "list" },
  { re: /^me\/broadcasts$/, kind: "list" },
  { re: new RegExp(`^communities/${UUID}/broadcasts/live$`), kind: "list" },
  { re: new RegExp(`^broadcasts/${UUID}$`), kind: "detail" },
];
const NAME_TIMEOUT = 3_000;

async function refs(token: string, items: Lite[]) {
  const communities = [...new Set(items.map((b) => b.community_id).filter((v): v is string => Boolean(v)))].slice(0, 20);
  const [profiles, cs] = await Promise.all([
    resolveBatchProfiles(items.map((b) => b.host_user_id), { timeoutMs: NAME_TIMEOUT }),
    Promise.all(
      communities.map((id) =>
        upstreamJson<{ name: string; slug: string }>("community", `/v1/communities/${id}`, { token, timeoutMs: NAME_TIMEOUT })
          .then((c) => [id, { name: c.name, slug: c.slug }] as const)
          .catch(() => null),
      ),
    ),
  ]);
  return { profiles, communities: Object.fromEntries(cs.filter((x) => x !== null)) };
}

export async function GET(req: Request, ctx: RouteCtx): Promise<Response> {
  const auth = await requireToken();
  if ("response" in auth) return auth.response;
  const { path } = await ctx.params;
  const joined = (path ?? []).join("/").toLowerCase();
  if (joined === "profiles") {
    // Chat names: public profile refs (display name, handle, avatar seed) of up to 50 ids.
    const ids = (new URL(req.url).searchParams.get("ids") ?? "")
      .split(",")
      .filter((x) => new RegExp(`^${UUID}$`, "i").test(x))
      .slice(0, 50);
    return privateJson({ profiles: await resolveBatchProfiles(ids, { timeoutMs: NAME_TIMEOUT }) });
  }
  if (joined === "discover") return discover(auth.token);
  const route = READS.find((r) => r.re.test(joined));
  if (!route) return privateJson({ error: "not_found", message: "Unknown route" }, 404);
  const limit = Number(new URL(req.url).searchParams.get("limit"));
  const q = Number.isInteger(limit) && limit >= 1 && limit <= 50 ? `?limit=${limit}` : "";
  let body: Record<string, unknown>;
  try {
    body = await upstreamJson<Record<string, unknown>>("broadcast", `/v1/${joined}${q}`, { token: auth.token, timeoutMs: 8_000 });
  } catch (err) {
    const e = err instanceof UpstreamError ? err : new UpstreamError(502, "upstream_error", "Live unavailable");
    return privateJson({ error: e.code, message: e.message }, e.status >= 400 && e.status < 600 ? e.status : 502);
  }
  if (route.kind === "detail") {
    return privateJson({ broadcast: body, ...(await refs(auth.token, [body as unknown as Lite])) });
  }
  const items = (body.items as Lite[] | undefined) ?? [];
  return privateJson({ ...body, ...(await refs(auth.token, items)) });
}

/**
 * GET /api/bff/live/discover (GL-ADR-044): what is live plus what
 * personalises Discovery, in parallel. Interests and follows only rank and
 * group; Broadcast already decided what the viewer may see, so a slow or
 * failed personal read degrades to an unpersonalised page, never an error.
 */
async function discover(token: string): Promise<Response> {
  const [live, interests, following] = await Promise.all([
    upstreamJson<{ items: Lite[] }>("broadcast", "/v1/broadcasts/live?limit=50", { token, timeoutMs: 8_000 }).catch((err: unknown) =>
      err instanceof Error ? err : new Error("live unavailable"),
    ),
    upstreamJson<{ topic_keys?: string[] }>("identity", "/me/interests", { token, timeoutMs: NAME_TIMEOUT }).catch(() => null),
    upstreamJson<{ items?: { user_id: string; state: string }[] }>("identity", "/me/follows?list=following&limit=50", { token, timeoutMs: NAME_TIMEOUT }).catch(
      () => null,
    ),
  ]);
  if (live instanceof Error) {
    const e = live instanceof UpstreamError ? live : new UpstreamError(502, "upstream_error", "Live unavailable");
    return privateJson({ error: e.code, message: e.message }, e.status >= 400 && e.status < 600 ? e.status : 502);
  }
  const items = live.items ?? [];
  return privateJson({
    items,
    ...(await refs(token, items)),
    interests: (interests?.topic_keys ?? []).slice(0, 50),
    following: (following?.items ?? []).filter((f) => f.state === "ACCEPTED").map((f) => f.user_id),
  });
}
