/**
 * Password login via Next.js BFF → Identity POST /auth/login.
 * Browser never calls Identity login directly (refresh stays in HttpOnly JWT).
 * See contracts/auth-login.md.
 */

import { tNow } from "../../i18n/now.ts";

export type LoginCredentials = {
  email: string;
  password: string;
};

export type LoginFailureReason =
  | "invalid_credentials"
  | "unconfirmed"
  | "rate_limited"
  | "unavailable"
  | "not_connected"
  | "invalid_input";

export type LoginResult =
  | { ok: true; onboardingCompleted: boolean }
  | { ok: false; reason: LoginFailureReason };

/**
 * Attempt email/password sign-in through the password-login BFF
 * (sets NextAuth session cookie; preserves typed Identity errors).
 */
export async function loginWithPassword(
  credentials: LoginCredentials,
): Promise<LoginResult> {
  const email = credentials.email.trim().toLowerCase();
  const password = credentials.password;
  if (!email || !password) {
    return { ok: false, reason: "invalid_credentials" };
  }

  let res: Response;
  try {
    res = await fetch("/api/auth/password-login", {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      body: JSON.stringify({ email, password }),
    });
  } catch {
    return { ok: false, reason: "unavailable" };
  }

  let data: {
    ok?: boolean;
    reason?: LoginFailureReason;
    onboardingCompleted?: boolean;
  } = {};
  try {
    data = (await res.json()) as typeof data;
  } catch {
    return { ok: false, reason: "unavailable" };
  }

  if (data.ok) {
    return {
      ok: true,
      onboardingCompleted: Boolean(data.onboardingCompleted),
    };
  }

  const reason = data.reason ?? (res.status === 503 ? "unavailable" : "invalid_credentials");
  return { ok: false, reason };
}

export function loginFailureMessage(reason: LoginFailureReason): string {
  switch (reason) {
    case "unconfirmed":
      return tNow("auth.errors.unconfirmed");
    case "rate_limited":
      return tNow("auth.errors.rateLimited");
    case "unavailable":
      return tNow("auth.errors.unavailable");
    case "not_connected":
      return tNow("auth.errors.notConnected");
    case "invalid_input":
    case "invalid_credentials":
    default:
      return tNow("auth.errors.invalidCredentials");
  }
}
