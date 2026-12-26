/**
 * Rules for the generic BFF gateway `/api/gw/{service}/{...path}`.
 *
 * The gateway exists so the browser never holds or sends an access token: the
 * route handler attaches the session's access token server-side. Each service
 * owns its authorization; this layer only refuses paths that must never be
 * reachable from a browser (internal routes, traversal, odd characters) and
 * says which public paths work without a session.
 *
 * Messaging keeps its own strict allowlist (`/api/messaging`, bff-routes.ts)
 * because those responses are enriched with profiles.
 * Leaf module (no imports) so node --test runs it directly.
 */

export type GatewayService = "identity" | "community" | "subscription" | "notification" | "search" | "media" | "cosmetics"
  | "publishing" | "broadcast" | "commerce" | "interpreter" | "voicememory" | "qa" | "catchup" | "lens" | "moderation";

export type GatewayMatch = {
  service: GatewayService;
  /** Upstream path, segments re-encoded, e.g. /v1/communities/abc */
  servicePath: string;
  /** True when the route works without a session (no token attached). */
  public: boolean;
};

const SEGMENT = /^[A-Za-z0-9._~@:-]{1,200}$/;

type ServiceRule = {
  /** Allowed first segments (or first two joined with "/"). */
  prefixes: string[];
  /** Paths (joined) that need no session. */
  publicPaths: RegExp[];
  methods: Set<string>;
  /** Joined paths refused even though the prefix matches. */
  deny?: RegExp[];
};

const ALL = new Set(["GET", "POST", "PUT", "PATCH", "DELETE"]);

const RULES: Record<GatewayService, ServiceRule> = {
  identity: {
    // /auth/login and /auth/refresh are deliberately absent: the NextAuth
    // routes own sign-in so refresh tokens never reach browser JS.
    prefixes: ["me", "users", "onboarding", "auth/register", "auth/verify-email", "auth/resend-verification",
      "auth/forgot-password", "auth/confirm-password-reset"],
    publicPaths: [/^auth\//, /^onboarding\/topics$/],
    methods: ALL,
  },
  community: { prefixes: ["v1"], publicPaths: [], methods: ALL },
  // Webhooks are server-to-server (PayOS → Traefik), never via a browser session.
  subscription: { prefixes: ["v1"], publicPaths: [/^v1\/plans$/], methods: ALL, deny: [/^v1\/webhooks(\/|$)/] },
  notification: { prefixes: ["v1"], publicPaths: [], methods: ALL },
  // Search & Ask (AI-2). POST v1/ask is an SSE stream: it goes through
  // /api/bff/ask, which streams instead of buffering the whole answer.
  search: {
    prefixes: ["v1/search", "v1/ask"],
    publicPaths: [],
    methods: new Set(["GET", "POST"]),
    deny: [/^v1\/ask$/],
  },
  // Voice (GL-ADR-032): join/leave/state/rosters/moderation. Media Control's
  // /internal routes (RTC admit, LiveKit webhook) are never reachable here.
  media: { prefixes: ["v1/voice"], publicPaths: [], methods: new Set(["GET", "POST"]) },
  // Profile cosmetics (GL-ADR-034): catalog, inventory, claims, loadout, effect triggers.
  cosmetics: { prefixes: ["v1"], publicPaths: [], methods: new Set(["GET", "POST", "PUT"]) },
  // GLINT & LIVE. Each service's /internal routes are never reachable here
  // (only the v1 prefix is allowed).
  publishing: { prefixes: ["v1"], publicPaths: [], methods: ALL },
  broadcast: { prefixes: ["v1"], publicPaths: [], methods: ALL },
  // PUT / DELETE: the host's live goal (GL-ADR-046); Commerce decides who may.
  commerce: { prefixes: ["v1"], publicPaths: [], methods: new Set(["GET", "POST", "PUT", "DELETE"]) },
  // Interpreter (AI-10, GL-ADR-062): message translation and live voice
  // sessions. The caption SSE stream goes through /api/bff/captions instead.
  interpreter: {
    prefixes: ["v1/translate", "v1/speech"],
    publicPaths: [],
    methods: new Set(["GET", "POST"]),
    deny: [/^v1\/speech\/sessions\/[^/]+\/captions$/],
  },
  // Voice Memory (AI-11, GL-ADR-064): meeting notes. DELETE starts the purge
  // (Voice Memory decides who may). The live notes SSE stream goes through
  // /api/bff/meeting-events instead.
  voicememory: {
    prefixes: ["v1/meetings"],
    publicPaths: [],
    methods: new Set(["GET", "POST", "DELETE"]),
    // SSE and the WAV briefing have their own BFF routes (the gateway forwards text bodies only).
    deny: [/^v1\/meetings\/[^/]+\/events$/, /^v1\/meetings\/[^/]+\/briefing\/audio$/],
  },
  // Q&A (AI-3): channel Q&A settings, the asker's suggestion cards, feedback,
  // knowledge cards and stats. Q&A decides who may; it has no DELETE route.
  qa: {
    prefixes: ["v1/channels", "v1/messages", "v1/suggestions", "v1/questions", "v1/communities", "v1/knowledge-cards"],
    publicPaths: [],
    methods: new Set(["GET", "POST", "PUT", "PATCH"]),
  },
  // Catch-up (AI-5, no Radio): a community's catch-up (JSON; the SSE form goes
  // through /api/bff/catchup-events), the Home overview, the daily digest,
  // settings (If-Match) and feedback. Catch-up decides who may.
  catchup: {
    prefixes: ["v1/communities", "v1/me/catchup", "v1/me/daily-digest", "v1/me/catchup-settings", "v1/digests"],
    publicPaths: [],
    methods: new Set(["GET", "POST", "PUT"]),
  },
  // Lens (AI-9, GL-ADR-066): channel settings, sources, GitHub and URL
  // bindings, manual sync and ask feedback. Lens decides who may. The ask SSE
  // stream goes through /api/bff/lens-ask and the GitHub OAuth callback through
  // /api/bff/lens-github/callback; the webhook is server-to-server only.
  lens: {
    prefixes: ["v1/channels", "v1/lens", "v1/github/pick"],
    publicPaths: [],
    methods: new Set(["GET", "POST", "PUT", "DELETE"]),
    deny: [/^v1\/channels\/[^/]+\/lens\/ask$/],
  },
  // AI Moderation (AI-1, GL-ADR-070): a community's settings, findings and the
  // "try a text" box. Moderation asks Community who may (MANAGE_COMMUNITY).
  moderation: {
    prefixes: ["v1/communities"],
    publicPaths: [],
    methods: new Set(["GET", "PUT", "POST"]),
  },
};

export function isGatewayService(s: string): s is GatewayService {
  return Object.prototype.hasOwnProperty.call(RULES, s);
}

/**
 * Match decoded path segments. Returns null (→ 404) for unknown services,
 * methods or prefixes, any "internal" segment, traversal, or characters
 * outside the segment charset.
 */
export function matchGatewayRoute(service: string, method: string, segments: readonly string[]): GatewayMatch | null {
  if (!isGatewayService(service)) return null;
  const rule = RULES[service];
  if (!rule.methods.has(method.toUpperCase())) return null;
  if (segments.length === 0 || segments.length > 12) return null;
  for (const s of segments) {
    if (s === "." || s === ".." || !SEGMENT.test(s) || s.toLowerCase() === "internal") return null;
  }
  const joined = segments.join("/");
  const ok = rule.prefixes.some((p) => joined === p || joined.startsWith(p + "/"));
  if (!ok || rule.deny?.some((re) => re.test(joined))) return null;
  return {
    service,
    servicePath: "/" + segments.map((s) => (s.startsWith("@") ? s : encodeURIComponent(s))).join("/"),
    public: rule.publicPaths.some((re) => re.test(joined)),
  };
}

/** Request headers forwarded upstream (never Authorization or cookies). */
export const FORWARD_REQUEST_HEADERS = ["content-type", "if-match", "if-none-match", "idempotency-key"] as const;

/**
 * Response headers returned to the browser (no Location: upstream URLs name
 * internal hosts). Idempotent-Replayed tells a replay from a first answer;
 * Retry-After paces a retry after 429/503 (GL-ADR-058).
 */
export const FORWARD_RESPONSE_HEADERS = ["content-type", "etag", "cache-control", "idempotent-replayed", "retry-after"] as const;

/**
 * Money routes wait longer than the default 8 s: their upstream chain
 * (service → Payment 8 s → PSP 5 s) must answer before the BFF gives up,
 * or the browser sees a 504 for a payment that went through.
 */
export const PAYMENT_TIMEOUT_MS = 15_000;

const PAYMENT_ROUTES: Partial<Record<string, RegExp[]>> = {
  commerce: [/^\/v1\/topups(\/|$)/, /^\/v1\/pack-orders(\/|$)/, /^\/v1\/broadcasts\/[^/]+\/gifts$/],
  subscription: [/^\/v1\/invoices\/[^/]+\/checkout$/, /^\/v1\/payments\//, /^\/v1\/payment-methods(\/|$)/, /^\/v1\/subscriptions(\/|$)/],
};

/**
 * A translation runs on the local model and may queue behind other requests
 * (interpreter profile timeout 45 s): the BFF waits a little longer.
 */
export const TRANSLATE_TIMEOUT_MS = 50_000;

/** Upstream timeout of one proxied request. */
export function upstreamTimeout(service: string, servicePath: string): number | undefined {
  if (service === "interpreter" && servicePath === "/v1/translate") return TRANSLATE_TIMEOUT_MS;
  // Ask / Catch me up run a model (voice_memory.ask profile timeout 30 s, then the local fallback).
  if (service === "voicememory" && /^\/v1\/meetings\/[^/]+\/(ask|catch-up)$/.test(servicePath)) return TRANSLATE_TIMEOUT_MS;
  // A community catch-up may summarise several segments before composing (AI-5).
  if (service === "catchup" && /^\/v1\/communities\/[^/]+\/catchup$/.test(servicePath)) return TRANSLATE_TIMEOUT_MS;
  // Trying a text may reach the judging model (AI-1, profile timeout 20 s behind a 20 s queue).
  if (service === "moderation" && servicePath.endsWith("/moderation/try")) return TRANSLATE_TIMEOUT_MS;
  return PAYMENT_ROUTES[service]?.some((re) => re.test(servicePath)) ? PAYMENT_TIMEOUT_MS : undefined;
}

/** Bounded query copy: at most 30 params, 500 chars each. */
export function boundedQuery(search: URLSearchParams): string | null {
  const out = new URLSearchParams();
  let n = 0;
  for (const [k, v] of search) {
    if (++n > 30 || k.length > 64 || v.length > 500) return null;
    out.append(k, v);
  }
  const s = out.toString();
  return s ? `?${s}` : "";
}

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const HANDLE_RE = /^[\p{L}\p{N}_]{3,32}$/u;
const ACTION_RE = /^[a-z][a-z-]{0,40}$/;

/** Collections whose next segment is a resource id (or an action word such as "read"). */
const ID_COLLECTIONS = new Set([
  "channels", "categories", "roles", "members", "bans", "notifications", "subscriptions", "invoices",
  "ownership-transfers", "join-requests", "overrides", "blocks", "sessions", "threads", "messages", "pins",
  "ask", "friends", "bindings", "asks",
]);

/**
 * Penetration layer 1: reject malformed ids before any cache or database work
 * (400). An id position must hold a UUID or a lowercase action word; community
 * ids may also be slugs; handles follow Identity's rule.
 */
export function validateParams(service: GatewayService, segments: readonly string[]): string | null {
  for (let i = 0; i + 1 < segments.length; i++) {
    const coll = segments[i];
    const next = segments[i + 1];
    if (service === "identity" && coll === "by-handle") {
      if (!HANDLE_RE.test(next)) return "handle";
      continue;
    }
    if (coll === "communities") {
      if (UUID_RE.test(next) || ACTION_RE.test(next) || (next.length >= 2 && next.length <= 80 && SLUG_RE.test(next))) continue;
      return "community id or slug";
    }
    if (ID_COLLECTIONS.has(coll) && !UUID_RE.test(next) && !ACTION_RE.test(next) && next !== "@me") {
      return `${coll} id`;
    }
  }
  return null;
}
