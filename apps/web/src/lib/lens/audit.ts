/**
 * Pure helpers for the Lens activity log (GET /v1/channels/{id}/lens/audit,
 * shaped by /api/bff/lens-audit). They map server codes to `lens.activity.*`
 * dictionary keys; an unknown code (a newer server) falls back to a generic
 * key instead of a raw string.
 */

import type { LensAuditEvent } from "@/lib/lens/api";

export type LensAuditPage = { items: LensAuditEvent[]; next_cursor: string | null };
export type LensAuditActorProfile = { displayName: string; handle: string };
export type LensAuditView = LensAuditPage & { profiles: Record<string, LensAuditActorProfile> };

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
export const AUDIT_PAGE_LIMIT = 30;

/** BFF input check: a UUID channel, an optional UUID cursor; anything else is refused or dropped. */
export function auditPageQuery(q: URLSearchParams): { channelId: string; query: string } | null {
  const channelId = q.get("channel_id") ?? "";
  if (!UUID.test(channelId)) return null;
  const up = new URLSearchParams({ limit: String(AUDIT_PAGE_LIMIT) });
  const cursor = q.get("cursor");
  if (cursor && UUID.test(cursor)) up.set("cursor", cursor);
  return { channelId: channelId.toLowerCase(), query: up.toString() };
}

const ACTIONS = new Set([
  "LENS_ENABLED",
  "LENS_DISABLED",
  "SETTINGS_CHANGED",
  "SOURCE_ADDED",
  "SOURCE_REMOVED",
  "SOURCE_REVOKED",
  "SOURCE_PURGED",
  "SYNC_REQUESTED",
]);

const REASONS = new Set(["UNBOUND", "REVOKED", "ASSET_DELETED", "LENS_DISABLED", "AI_DISABLED"]);

export function auditActionKey(action: string): string {
  return ACTIONS.has(action) ? `lens.activity.action.${action}` : "lens.activity.action.SETTINGS_CHANGED";
}

/** Null when the row has no reason, or the reason only repeats the action (a person removing a source). */
export function auditReasonKey(action: string, reason: string | null): string | null {
  if (!reason) return null;
  if (action === "SOURCE_REMOVED" && reason === "UNBOUND") return null;
  return REASONS.has(reason) ? `lens.activity.reason.${reason}` : "lens.activity.reason.other";
}

export type ActorLabel = { key: string; params?: Record<string, string> };

/**
 * "You", "GLITCH" (system), the member's display name, or, when Identity gave
 * no name, "Member 3f9c01ab": the id's last 8 characters. A UUIDv7 starts with
 * its timestamp, so the first 8 would match for accounts made a minute apart.
 */
export function auditActorLabel(
  actorType: string,
  actorId: string | null,
  meId: string | null,
  profile?: LensAuditActorProfile | null,
): ActorLabel {
  if (actorType !== "USER" || !actorId) return { key: "lens.activity.system" };
  if (meId && actorId === meId) return { key: "lens.activity.you" };
  if (profile?.displayName) return { key: "lens.activity.named", params: { name: profile.displayName } };
  return { key: "lens.activity.member", params: { id: actorId.replace(/-/g, "").slice(-8) } };
}
