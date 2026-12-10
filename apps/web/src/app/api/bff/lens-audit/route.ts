import { resolveBatchProfiles } from "@/lib/api/identity-internal";
import { privateJson, requireToken } from "@/lib/bff/session";
import { upstreamJson, UpstreamError } from "@/lib/bff/upstream";
import { auditPageQuery, type LensAuditPage } from "@/lib/lens/audit";

/**
 * GET /api/bff/lens-audit?channel_id=&cursor=
 * One page of the channel's Lens audit trail plus the actors' names (one
 * Identity resolve-batch per page). Lens decides who may read it (403 for
 * non-managers, 404 for a channel the caller cannot read); Identity failing
 * only loses names, the log still renders.
 */
export async function GET(req: Request): Promise<Response> {
  const auth = await requireToken();
  if ("response" in auth) return auth.response;
  const parsed = auditPageQuery(new URL(req.url).searchParams);
  if (!parsed) return privateJson({ error: "invalid_request", message: "channel_id must be a UUID" }, 400);

  let page: LensAuditPage;
  try {
    page = await upstreamJson<LensAuditPage>(
      "lens",
      `/v1/channels/${parsed.channelId}/lens/audit?${parsed.query}`,
      { token: auth.token, timeoutMs: 6_000 },
    );
  } catch (err) {
    const e = err instanceof UpstreamError ? err : new UpstreamError(502, "upstream_error", "Lens unavailable");
    return privateJson({ error: e.code, message: "Lens activity unavailable" }, e.status >= 400 ? e.status : 502);
  }
  const actorIds = page.items.map((i) => i.actor_id).filter((v): v is string => Boolean(v));
  const refs = actorIds.length > 0 ? await resolveBatchProfiles(actorIds, { timeoutMs: 3_000 }) : {};
  const profiles: Record<string, { displayName: string; handle: string }> = {};
  for (const [id, ref] of Object.entries(refs)) profiles[id] = { displayName: ref.displayName, handle: ref.handle };
  return privateJson({ ...page, profiles });
}
