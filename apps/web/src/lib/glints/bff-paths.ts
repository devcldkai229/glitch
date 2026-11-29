/**
 * Read paths the Glints BFF aggregate (/api/bff/glints/...) forwards to
 * Publishing. Leaf module (no imports) so node --test runs it directly.
 * Writes go through the generic gateway (/api/gw/publishing/v1/...).
 */

const UUID = "[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}";

export type GlintReadKind = "page" | "detail" | "comments" | "collection" | "collections";

const READS: Array<{ re: RegExp; kind: GlintReadKind }> = [
  { re: new RegExp(`^flow$`), kind: "page" },
  { re: new RegExp(`^me/(glints|bookmarks)$`), kind: "page" },
  { re: new RegExp(`^users/${UUID}/glints$`), kind: "page" },
  { re: new RegExp(`^communities/${UUID}/glints$`), kind: "page" },
  { re: new RegExp(`^communities/${UUID}/categories/${UUID}/glints$`), kind: "page" },
  { re: new RegExp(`^channels/${UUID}/glints$`), kind: "page" },
  { re: new RegExp(`^glints/${UUID}$`), kind: "detail" },
  { re: new RegExp(`^glints/${UUID}/comments$`), kind: "comments" },
  { re: new RegExp(`^glints/${UUID}/relays$`), kind: "page" },
  { re: new RegExp(`^collections/${UUID}$`), kind: "collection" },
  { re: new RegExp(`^(users/${UUID}|me)/collections$`), kind: "collections" },
];

/** Classifies a joined path ("users/<id>/glints"), or null when not allowed. */
export function matchGlintRead(path: string): GlintReadKind | null {
  const p = path.toLowerCase();
  for (const r of READS) if (r.re.test(p)) return r.kind;
  return null;
}

/** Query keys forwarded upstream (anything else is dropped). */
export function glintQuery(search: URLSearchParams): string {
  const out = new URLSearchParams();
  const limit = Number(search.get("limit"));
  if (Number.isInteger(limit) && limit >= 1 && limit <= 50) out.set("limit", String(limit));
  const cursor = search.get("cursor");
  if (cursor && cursor.length <= 300 && /^[A-Za-z0-9_-]+$/.test(cursor)) out.set("cursor", cursor);
  const state = search.get("state");
  if (state && /^[a-z_,]{1,80}$/i.test(state)) out.set("state", state);
  const parent = search.get("parent");
  if (parent && new RegExp(`^${UUID}$`, "i").test(parent)) out.set("parent", parent);
  const mode = search.get("mode");
  if (mode === "latest" || mode === "trending" || mode === "following") out.set("mode", mode);
  const s = out.toString();
  return s ? `?${s}` : "";
}
