/** Maps a Lens / BFF error code to a `lens.errors.*` dictionary key. */

const KNOWN = new Set([
  "url_rejected",
  "consent_required",
  "already_bound",
  "binding_limit",
  "lens_disabled",
  "github_unconfigured",
  "github_permission",
  "private_repo_public_channel",
  "app_not_installed",
  "ai_disabled",
  "rate_limited",
  "budget_exceeded",
  "forbidden",
  "not_found",
  "invalid_input",
  "invalid_state",
  "github_denied",
  "unavailable",
]);

export function lensErrorKey(code: string | undefined, status?: number): string {
  if (code && KNOWN.has(code)) return `lens.errors.${code}`;
  if (status === 403) return "lens.errors.forbidden";
  if (status === 404) return "lens.errors.not_found";
  if (status === 429) return "lens.errors.rate_limited";
  if (status !== undefined && status >= 500) return "lens.errors.unavailable";
  return "lens.actionFailed";
}
