/**
 * One place that turns Messaging error codes into user-facing text.
 * Leaf module (no imports).
 */

export class MessagingError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "MessagingError";
    this.status = status;
    this.code = code;
  }
}

const MESSAGES: Record<string, string> = {
  THREAD_CLOSED: "This thread is locked — new replies are disabled.",
  PIN_LIMIT: "This channel already has 50 pinned messages. Unpin one first.",
  REACTION_LIMIT: "This message already has 20 different reactions.",
  RATE_LIMITED: "You're sending too fast. Wait a few seconds and try again.",
  SLOWMODE: "Slowmode is on in this channel. Wait before sending again.",
  VERSION_CONFLICT: "This was changed by someone else. Reload and try again.",
  REPLY_INVALID: "The message you replied to is no longer available here.",
  NOT_THREADABLE: "A thread reply cannot start another thread.",
  IDEMPOTENCY_MISMATCH: "A different message was already sent with this id.",
  ATTACHMENT_INVALID: "One of the attachments is not available.",
  UNSUPPORTED: "That emoji is not available yet.",
  NOT_FOUND: "This message or channel is not available.",
  FORBIDDEN: "You don't have permission to do that.",
  unauthorized: "Your session expired. Sign in again.",
  invalid_input: "That request was not valid.",
  unavailable: "Messaging is temporarily unavailable. Try again shortly.",
  timeout: "Messaging took too long to respond. Try again.",
};

export function messagingErrorText(err: unknown): string {
  if (err instanceof MessagingError) {
    return MESSAGES[err.code] ?? (err.status >= 500 ? MESSAGES.unavailable : "Something went wrong. Try again.");
  }
  return "Network error — check your connection and try again.";
}

/** 401 means the session is gone: the caller redirects to /login. */
export function isUnauthorized(err: unknown): boolean {
  return err instanceof MessagingError && err.status === 401;
}
