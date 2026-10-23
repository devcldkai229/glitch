import { api } from "@/lib/axios";
import { IdentityApiError, normalizeApiError } from "@/lib/api/errors";

export type MeProfile = {
  id: string;
  handle: string;
  display_name: string;
  status: string;
  profile_visibility: string;
  avatar_kind: string;
  avatar_style?: string | null;
  avatar_seed?: string | null;
  avatar_object_key?: string | null;
  onboarding_completed_at?: string | null;
  created_at: string;
  updated_at: string;
};

async function unwrap<T>(fn: () => Promise<{ data: T }>): Promise<T> {
  try {
    const res = await fn();
    return res.data;
  } catch (err) {
    throw normalizeApiError(err);
  }
}

export async function registerAccount(email: string, password: string) {
  return unwrap(() =>
    api.post<{ email: string; user_confirmed: boolean }>(
      "/identity/auth/register",
      { email, password },
    ),
  );
}

export async function verifyEmail(email: string, code: string) {
  return unwrap(() =>
    api.post<{ email: string; confirmed: boolean }>(
      "/identity/auth/verify-email",
      { email, code },
    ),
  );
}

export async function resendVerification(email: string) {
  return unwrap(() =>
    api.post<{ email: string }>("/identity/auth/resend-verification", {
      email,
    }),
  );
}

export async function forgotPassword(email: string) {
  return unwrap(() =>
    api.post<{ email: string }>("/identity/auth/forgot-password", { email }),
  );
}

/** Confirms reset code; server emails a temporary password (never returned in body). */
export async function confirmPasswordReset(email: string, code: string) {
  return unwrap(() =>
    api.post<{ email: string }>("/identity/auth/confirm-password-reset", {
      email,
      code,
    }),
  );
}

export async function getMe(accessToken: string) {
  return unwrap(() =>
    api.get<MeProfile>("/identity/me", {
      headers: { Authorization: `Bearer ${accessToken}` },
    }),
  );
}

export async function patchMe(
  accessToken: string,
  body: {
    display_name?: string;
    handle?: string;
    avatar_kind?: string;
    avatar_style?: string;
    avatar_seed?: string;
  },
) {
  return unwrap(() =>
    api.patch<MeProfile>("/identity/me", body, {
      headers: { Authorization: `Bearer ${accessToken}` },
    }),
  );
}

export async function putInterests(accessToken: string, topicKeys: string[]) {
  return unwrap(() =>
    api.put<{ topic_keys: string[] }>(
      "/identity/me/interests",
      { topic_keys: topicKeys },
      { headers: { Authorization: `Bearer ${accessToken}` } },
    ),
  );
}

export async function completeOnboarding(accessToken: string) {
  return unwrap(() =>
    api.post<MeProfile>("/identity/me/onboarding/complete", null, {
      headers: { Authorization: `Bearer ${accessToken}` },
    }),
  );
}

export async function avatarUploadIntent(
  accessToken: string,
  contentType: string,
  size: number,
) {
  return unwrap(() =>
    api.post<{
      object_key: string;
      upload_url: string;
      expires_in: number;
      max_bytes: number;
      content_type: string;
    }>(
      "/identity/me/avatar/upload-intent",
      { content_type: contentType, size },
      { headers: { Authorization: `Bearer ${accessToken}` } },
    ),
  );
}

export async function avatarComplete(accessToken: string, objectKey: string) {
  return unwrap(() =>
    api.post<MeProfile>(
      "/identity/me/avatar/complete",
      { object_key: objectKey },
      { headers: { Authorization: `Bearer ${accessToken}` } },
    ),
  );
}

export async function uploadFileToPresignedUrl(
  uploadUrl: string,
  file: File,
  contentType: string,
) {
  const res = await fetch(uploadUrl, {
    method: "PUT",
    headers: { "Content-Type": contentType },
    body: file,
  });
  if (!res.ok) {
    throw new IdentityApiError(
      res.status,
      "upload_failed",
      "Avatar upload to storage failed",
    );
  }
}
