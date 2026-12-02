/**
 * Plan-limit errors (409 QUOTA_EXCEEDED {feature, limit}) from Community,
 * Messaging and the BFF gateway, turned into a user message that names the
 * limit and points to the plans page.
 */

import { MessagingError } from "./errors";

export type QuotaDetails = { feature?: string; limit?: number };

const KNOWN = new Set([
  "community.owned_max",
  "community.channel_max",
  "community.member_limit",
  "message.attachment_max_mb",
  "upload.storage_mb_month",
]);

export function isMessagingLiveQuota(err: unknown): err is MessagingError {
  return err instanceof MessagingError && err.code === "QUOTA_EXCEEDED";
}

/** Message for a quota error; `t` is the i18n translator. */
export function quotaMessage(t: (key: string, vars?: Record<string, string | number>) => string, err: unknown): string {
  const withDetails = err as { details?: unknown } | null;
  const d: QuotaDetails =
    err instanceof MessagingError
      ? ((err.details ?? {}) as QuotaDetails)
      : withDetails && typeof withDetails.details === "object"
        ? (withDetails.details as QuotaDetails)
        : ((err ?? {}) as QuotaDetails);
  if (d.feature && KNOWN.has(d.feature)) return t(`quota.${d.feature}`, { limit: d.limit ?? 0 });
  return t("quota.generic");
}
