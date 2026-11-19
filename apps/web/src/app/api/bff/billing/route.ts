import { privateJson, requireToken } from "@/lib/bff/session";
import { part, upstreamJson, type Part } from "@/lib/bff/upstream";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * GET /api/bff/billing?scope=USER | ?scope=COMMUNITY&id=<uuid>
 * Plans, current subscription, first invoice page and usage in one request
 * (four parallel Subscription calls). Subscription authorizes the subscriber
 * (a community needs MANAGE_COMMUNITY); a failed overview is the page error.
 */
export async function GET(req: Request): Promise<Response> {
  const auth = await requireToken();
  if ("response" in auth) return auth.response;
  const q = new URL(req.url).searchParams;
  const scope = q.get("scope") === "COMMUNITY" ? "COMMUNITY" : "USER";
  const id = q.get("id") ?? "";
  if (scope === "COMMUNITY" && !UUID.test(id)) {
    return privateJson({ error: "invalid_input", message: "community id required" }, 400);
  }
  const t = { token: auth.token, timeoutMs: 6_000 };
  const subscriber = scope === "COMMUNITY" ? `subscriber_type=COMMUNITY&subscriber_id=${id}` : "subscriber_type=USER";
  const overviewPath = scope === "COMMUNITY" ? `/v1/communities/${id}/billing` : "/v1/me/billing";

  const [overview, plans, invoices, usage] = await Promise.all([
    part(upstreamJson("subscription", overviewPath, t)),
    part(upstreamJson("subscription", `/v1/plans?scope=${scope}`, t)),
    part(upstreamJson("subscription", `/v1/invoices?${subscriber}&limit=10`, t)),
    part(upstreamJson("subscription", `/v1/usage?${subscriber}`, t)),
  ]);
  if (!overview.ok) {
    return privateJson({ error: overview.code, message: "Billing unavailable" }, overview.status >= 400 ? overview.status : 502);
  }
  const errors: Record<string, string> = {};
  const opt = (key: string, p: Part<unknown>) => {
    if (p.ok) return p.data;
    errors[key] = p.code;
    return null;
  };
  return privateJson({
    scope,
    overview: overview.data,
    plans: opt("plans", plans),
    invoices: opt("invoices", invoices),
    usage: opt("usage", usage),
    errors,
  });
}
