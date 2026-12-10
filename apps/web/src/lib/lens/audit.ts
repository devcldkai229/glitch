/**
 * Pure helpers for the Lens activity log (GET /v1/channels/{id}/lens/audit).
 * They map server codes to `lens.activity.*` dictionary keys; an unknown code
 * (a newer server) falls back to a generic key instead of a raw string.
 */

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

/** "You", "GLITCH" (system) or "Member 0193ab12" (the id's first 8 characters). */
export function auditActorLabel(actorType: string, actorId: string | null, meId: string | null): ActorLabel {
  if (actorType !== "USER" || !actorId) return { key: "lens.activity.system" };
  if (meId && actorId === meId) return { key: "lens.activity.you" };
  return { key: "lens.activity.member", params: { id: actorId.slice(0, 8) } };
}
