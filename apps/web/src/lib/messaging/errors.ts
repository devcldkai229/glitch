/**
 * One place that turns Messaging error codes into user-facing text, in the
 * page's language (src/i18n).
 */

import { tNow } from "../../i18n/now.ts";

export class MessagingError extends Error {
  readonly status: number;
  readonly code: string;
  /** Extra fields of the error body (e.g. {feature, limit} on QUOTA_EXCEEDED). */
  readonly details?: Record<string, unknown>;

  constructor(status: number, code: string, message: string, details?: Record<string, unknown>) {
    super(message);
    this.name = "MessagingError";
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

// Codes with a user-facing message (keys of messagingErrors in src/i18n/messages).
const KNOWN = new Set([
  "THREAD_CLOSED", "PIN_LIMIT", "REACTION_LIMIT", "RATE_LIMITED", "SLOWMODE", "VERSION_CONFLICT",
  "REPLY_INVALID", "NOT_THREADABLE", "IDEMPOTENCY_MISMATCH", "ATTACHMENT_INVALID", "UNSUPPORTED",
  "NOT_FOUND", "FORBIDDEN", "QUOTA_EXCEEDED", "unauthorized", "invalid_input", "unavailable", "timeout",
]);

export function messagingErrorText(err: unknown): string {
  if (err instanceof MessagingError) {
    if (KNOWN.has(err.code)) return tNow(`messagingErrors.${err.code}`);
    return err.status >= 500 ? tNow("messagingErrors.unavailable") : tNow("common.somethingWrong");
  }
  return tNow("common.networkError");
}

/** 401 means the session is gone: the caller redirects to /login. */
export function isUnauthorized(err: unknown): boolean {
  return err instanceof MessagingError && err.status === 401;
}
