import axios from "axios";

export type ApiErrorBody = {
  error?: string;
  message?: string;
};

export class IdentityApiError extends Error {
  readonly code: string;
  readonly status: number;
  /** Other fields of the error body (e.g. {feature, limit} on QUOTA_EXCEEDED). */
  readonly details: Record<string, unknown>;

  constructor(status: number, code: string, message: string, details: Record<string, unknown> = {}) {
    super(message);
    this.name = "IdentityApiError";
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

export function normalizeApiError(err: unknown): IdentityApiError {
  if (err instanceof IdentityApiError) {
    return err;
  }
  if (axios.isAxiosError(err)) {
    const status = err.response?.status ?? 0;
    const data = err.response?.data as ApiErrorBody | undefined;
    const code = data?.error ?? (status === 0 ? "network_error" : "http_error");
    const message =
      data?.message ??
      (status === 0
        ? "Network error — check your connection"
        : err.message || "Request failed");
    return new IdentityApiError(status, code, message, (data ?? {}) as Record<string, unknown>);
  }
  if (err instanceof Error) {
    return new IdentityApiError(0, "unknown", err.message);
  }
  return new IdentityApiError(0, "unknown", "Unexpected error");
}
