/**
 * Allowlist for the Messaging BFF catch-all (`/api/messaging/[...path]`).
 * Only these (method, path) pairs reach the Messaging service; everything else
 * is a 404 at the BFF. Each route names the profile ids its response needs.
 * Leaf module (no imports) so node --test runs it directly.
 */

export type HttpMethod = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

/** How to collect user ids for Identity resolve-batch from the upstream body. */
export type ProfileShape =
  | "none"
  | "message" // a single message
  | "items" // { items: message[] }
  | "replies" // { thread, items: message[] }
  | "pins" // { items: [{ message, pinned_by }] }
  | "reports" // { items: [{ message, resolved_by? }] } (reporters are never exposed)
  | "reactors" // { user_ids: [] }
  | "revisions" // { items: [{ editor_id }] }
  | "thread" // single thread
  | "threads" // { items: thread[] }
  | "dm" // one direct conversation { peer_user_id, last_message }
  | "dms"; // { items: dm[] }

export type RouteMatch = {
  /** Upstream path, e.g. /v1/channels/<uuid>/messages */
  servicePath: string;
  shape: ProfileShape;
};

const UUID = "[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}";
/** A reaction key segment: percent-encoded or raw, bounded, no slash. */
const KEY = "[^/]{1,200}";

type Rule = { method: HttpMethod; re: RegExp; shape: ProfileShape };

function rule(method: HttpMethod, pattern: string, shape: ProfileShape): Rule {
  const src = pattern.replaceAll("{id}", UUID).replaceAll("{key}", KEY);
  return { method, re: new RegExp(`^${src}$`), shape };
}

// Paths are relative to the Messaging service root (after /api/messaging).
const RULES: Rule[] = [
  // Messages (#1–#8)
  rule("GET", "channels/{id}/messages", "items"),
  rule("POST", "channels/{id}/messages", "message"),
  rule("GET", "channels/{id}/messages/{id}", "message"),
  rule("PATCH", "channels/{id}/messages/{id}", "message"),
  rule("DELETE", "channels/{id}/messages/{id}", "message"),
  rule("GET", "channels/{id}/messages/{id}/revisions", "revisions"),
  // Reactions (#9–#11)
  rule("PUT", "channels/{id}/messages/{id}/reactions/{key}/@me", "none"),
  rule("DELETE", "channels/{id}/messages/{id}/reactions/{key}/@me", "none"),
  rule("GET", "channels/{id}/messages/{id}/reactions/{key}", "reactors"),
  // Threads (#13–#17)
  rule("POST", "channels/{id}/messages/{id}/thread", "thread"),
  rule("GET", "channels/{id}/threads", "threads"),
  rule("GET", "threads/{id}/messages", "replies"),
  rule("POST", "threads/{id}/messages", "message"),
  rule("PATCH", "threads/{id}", "thread"),
  // Pins (#18–#20)
  rule("PUT", "channels/{id}/pins/{id}", "none"),
  rule("DELETE", "channels/{id}/pins/{id}", "none"),
  rule("GET", "channels/{id}/pins", "pins"),
  // Message reports and the moderation queue (GL-ADR-056); Messaging decides
  // who moderates (Community MANAGE_MESSAGES per channel).
  rule("POST", "channels/{id}/messages/{id}/reports", "none"),
  // The author of a message hidden by AI moderation asks for a second look (GL-ADR-070).
  rule("POST", "channels/{id}/messages/{id}/appeal", "none"),
  rule("GET", "communities/{id}/reports", "reports"),
  rule("POST", "reports/{id}/resolve", "none"),
  // Read state (#21) and unread counts for the channel list (#22)
  rule("PUT", "channels/{id}/read", "none"),
  rule("POST", "read-states/query", "none"),
  // Attachments (#23–#25): the file bytes go straight to storage with the
  // presigned PUT; only the small intent/complete/url calls pass the BFF.
  rule("POST", "channels/{id}/uploads", "none"),
  rule("POST", "uploads/{id}/complete", "none"),
  rule("GET", "attachments/{id}/url", "none"),
  // Sticker picker (catalog + the caller's favorites/recents). Files have their
  // own binary route: /api/stickers/file/[id].
  rule("GET", "sticker-packs", "none"),
  rule("GET", "sticker-packs/{id}/stickers", "none"),
  rule("GET", "stickers/search", "none"),
  rule("GET", "me/sticker-favorites", "none"),
  rule("PUT", "me/sticker-favorites/{id}", "none"),
  rule("DELETE", "me/sticker-favorites/{id}", "none"),
  rule("GET", "me/sticker-recents", "none"),
  // 1:1 direct messages (GL-ADR-031). Their messages use the channel routes
  // above with the conversation id; Messaging authorizes both participants.
  rule("POST", "dms", "dm"),
  rule("GET", "dms", "dms"),
  rule("GET", "dms/unread", "none"),
  rule("GET", "dms/{id}", "dm"),
  rule("DELETE", "dms/{id}", "none"),
  // DM typing (community channels announce typing over the Realtime socket).
  rule("POST", "channels/{id}/typing", "none"),
];

/** Query parameters forwarded upstream; anything else is dropped. */
export const ALLOWED_QUERY = new Set([
  "before_seq",
  "after_seq",
  "around_seq",
  "limit",
  "cursor",
  "state",
  "before",
  "after",
  "q",
]);

/**
 * Match decoded path segments (as Next gives them) against the allowlist.
 * Segments are re-encoded for the upstream URL; a segment containing "/" or
 * ".." never matches (no path traversal into other upstream routes).
 */
export function matchMessagingRoute(method: string, segments: readonly string[]): RouteMatch | null {
  if (segments.length === 0 || segments.some((s) => s === "" || s === "." || s === ".." || s.includes("/"))) {
    return null;
  }
  const rel = segments.join("/");
  const m = method.toUpperCase();
  for (const r of RULES) {
    if (r.method === m && r.re.test(rel)) {
      const encoded = segments.map((s) => (s === "@me" ? s : encodeURIComponent(s)));
      return { servicePath: "/v1/" + encoded.join("/"), shape: r.shape };
    }
  }
  return null;
}

/** Copy only allowlisted query params. */
export function filterQuery(search: URLSearchParams): string {
  const out = new URLSearchParams();
  for (const [k, v] of search) {
    if (ALLOWED_QUERY.has(k) && v.length <= 200) out.append(k, v);
  }
  const s = out.toString();
  return s ? `?${s}` : "";
}

type AnyRecord = Record<string, unknown>;

function str(v: unknown): string | null {
  return typeof v === "string" && v.length > 0 ? v : null;
}

function messageIds(m: unknown, out: Set<string>) {
  if (!m || typeof m !== "object") return;
  const r = m as AnyRecord;
  const author = str(r.author_id);
  if (author) out.add(author);
  const reply = r.reply_to as AnyRecord | null | undefined;
  const replyAuthor = reply ? str(reply.author_id) : null;
  if (replyAuthor) out.add(replyAuthor);
}

function dmIds(d: unknown, out: Set<string>) {
  if (!d || typeof d !== "object") return;
  const r = d as AnyRecord;
  const peer = str(r.peer_user_id);
  if (peer) out.add(peer);
  const last = r.last_message as AnyRecord | undefined;
  const author = last ? str(last.author_id) : null;
  if (author) out.add(author);
}

/** Distinct user ids a response needs profiles for (bounded by the page size). */
export function collectProfileIds(shape: ProfileShape, body: unknown): string[] {
  const out = new Set<string>();
  if (!body || typeof body !== "object") return [];
  const b = body as AnyRecord;
  const items = Array.isArray(b.items) ? (b.items as unknown[]) : [];
  switch (shape) {
    case "message":
      messageIds(b, out);
      break;
    case "items":
      items.forEach((m) => messageIds(m, out));
      break;
    case "replies": {
      items.forEach((m) => messageIds(m, out));
      const t = b.thread as AnyRecord | undefined;
      const by = t ? str(t.created_by) : null;
      if (by) out.add(by);
      break;
    }
    case "pins":
      for (const it of items) {
        const r = it as AnyRecord;
        messageIds(r.message, out);
        const by = str(r.pinned_by);
        if (by) out.add(by);
      }
      break;
    case "reports":
      for (const it of items) {
        const r = it as AnyRecord;
        messageIds(r.message, out);
        const by = str(r.resolved_by);
        if (by) out.add(by);
      }
      break;
    case "reactors":
      if (Array.isArray(b.user_ids)) for (const id of b.user_ids) if (str(id)) out.add(id as string);
      break;
    case "revisions":
      for (const it of items) {
        const id = str((it as AnyRecord).editor_id);
        if (id) out.add(id);
      }
      break;
    case "thread": {
      const by = str(b.created_by);
      if (by) out.add(by);
      break;
    }
    case "threads":
      for (const it of items) {
        const by = str((it as AnyRecord).created_by);
        if (by) out.add(by);
      }
      break;
    case "dm":
      dmIds(b, out);
      break;
    case "dms":
      items.forEach((d) => dmIds(d, out));
      break;
    case "none":
      break;
  }
  return [...out];
}
