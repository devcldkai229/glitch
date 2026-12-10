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

/** Codes a source can carry (`error_code`): file rejections, budgets, sync and fetch failures. */
const SOURCE_CODES = new Set([
  "binary_content",
  "budget_exceeded",
  "corrupt_file",
  "encrypted",
  "no_text",
  "ocr_budget",
  "ocr_unavailable",
  "parser_crashed",
  "parser_error",
  "scan_pending",
  "timeout",
  "too_large",
  "too_many_cells",
  "too_many_pages",
  "unavailable",
  "unsupported_type",
  "zip_bomb",
]);

/** Maps a source `error_code` to a `lens.sourceErrors.*` key; GitHub and URL codes share one key each. */
export function sourceErrorKey(code: string): string {
  if (SOURCE_CODES.has(code)) return `lens.sourceErrors.${code}`;
  if (code.startsWith("github_")) return "lens.sourceErrors.github";
  if (code.startsWith("url_")) return "lens.sourceErrors.url";
  return "lens.sourceErrors.other";
}
