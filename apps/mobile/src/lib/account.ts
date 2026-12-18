/**
 * Account calls through the BFF gateway (`/api/gw/identity/*`). Register,
 * verification and password reset are public routes there (rate limited per
 * IP); profile and onboarding calls carry the session.
 */
import type { MeProfile, PatchMeBody, PatchPreferencesBody, PreferencesDto } from "@glitch/client/api/identity-types";
import { api } from "./api";

const id = (path: string) => `/api/gw/identity/${path}`;

export type RegisterResult = { email: string; user_confirmed: boolean; verification_ticket?: string };

export const account = {
  register: (email: string, password: string) =>
    api<RegisterResult>("POST", id("auth/register"), { body: { email, password }, anonymous: true }),
  verifyEmail: (email: string, code: string, ticket: string | null) =>
    api<{ confirmed: boolean }>("POST", id("auth/verify-email"), { body: { email, code, ticket: ticket ?? "" }, anonymous: true }),
  resendVerification: (email: string) => api<{ email: string }>("POST", id("auth/resend-verification"), { body: { email }, anonymous: true }),
  forgotPassword: (email: string) => api<{ email: string }>("POST", id("auth/forgot-password"), { body: { email }, anonymous: true }),
  confirmReset: (email: string, code: string, newPassword: string) =>
    api<{ email: string }>("POST", id("auth/confirm-password-reset"), {
      body: { email, code, new_password: newPassword },
      anonymous: true,
    }),

  me: () => api<MeProfile>("GET", id("me")),
  patchMe: (body: PatchMeBody) => api<MeProfile>("PATCH", id("me"), { body }),
  handleAvailable: (handle: string) => api<{ available: boolean }>("GET", id("users/handle-availability"), { query: { handle } }),
  topics: () => api<{ topics: { key: string; label: string }[] }>("GET", id("onboarding/topics")),
  putInterests: (keys: string[]) => api<{ topic_keys: string[] }>("PUT", id("me/interests"), { body: { topic_keys: keys } }),
  avatarDicebear: (style: string, seed: string) => api<MeProfile>("PUT", id("me/avatar/dicebear"), { body: { style, seed } }),
  avatarUploadIntent: (contentType: string, size: number) =>
    api<{ object_key: string; upload_url: string; max_bytes: number; content_type: string }>("POST", id("me/avatar/upload-intent"), {
      body: { content_type: contentType, size },
    }),
  avatarComplete: (objectKey: string) => api<MeProfile>("POST", id("me/avatar/complete"), { body: { object_key: objectKey } }),
  preferences: () => api<PreferencesDto>("GET", id("me/preferences")),
  patchPreferences: (body: PatchPreferencesBody) => api<PreferencesDto>("PATCH", id("me/preferences"), { body }),
  completeOnboarding: () => api<MeProfile>("POST", id("me/onboarding/complete")),
};

/** Uploads a picked photo as the avatar (presigned PUT, then complete). */
export async function uploadAvatar(file: { uri: string; type: string; size: number }): Promise<MeProfile> {
  const intent = await account.avatarUploadIntent(file.type, file.size);
  const blob = await (await fetch(file.uri)).blob();
  const res = await fetch(intent.upload_url, { method: "PUT", headers: { "Content-Type": intent.content_type || file.type }, body: blob });
  if (!res.ok) throw new Error("upload_failed");
  return account.avatarComplete(intent.object_key);
}

const KNOWN = new Set([
  "invalid_input",
  "invalid_code",
  "weak_password",
  "email_taken",
  "expired",
  "rate_limited",
  "unconfirmed",
  "handle_taken",
  "already_confirmed",
  "mail_unavailable",
  "network_error",
  "unknown_topic",
]);

/** i18n key for an account error code (unknown codes read as "unavailable"). */
export function accountErrorKey(code: string | undefined): string {
  return `account.errors.${code && KNOWN.has(code) ? code : "unavailable"}`;
}
