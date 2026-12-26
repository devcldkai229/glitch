import { api } from "@/lib/axios";
import { IdentityApiError, normalizeApiError } from "@/lib/api/errors";
import type { IdentityClient } from "@/lib/api/identity-client";
import type {
  MeProfile,
  PatchMeBody,
  PatchPreferencesBody,
  PreferencesDto,
  InterestsPutResponse,
  CursorList,
  BlockListItemDto,
  BlockDto,
  CreateBlockBody,
  SessionItemDto,
  DeletionRequestDto,
  AvatarUploadIntentResponse,
  AvatarAccessResponse,
  DiceBearBody,
} from "@/lib/api/identity-types";

export type { MeProfile, PatchMeBody } from "@/lib/api/identity-types";
export type * from "@/lib/api/identity-types";

async function unwrap<T>(fn: () => Promise<{ data: T }>): Promise<T> {
  try {
    const res = await fn();
    return res.data;
  } catch (err) {
    throw normalizeApiError(err);
  }
}

/** The BFF gateway attaches the token server-side; nothing to send from the browser. */
function authHeaders(accessToken: string): Record<string, string> {
  void accessToken; // kept for the IdentityClient signature
  return {};
}

export async function registerAccount(email: string, password: string) {
  return unwrap(() =>
    api.post<{ email: string; user_confirmed: boolean; verification_ticket?: string }>(
      "/identity/auth/register",
      { email, password },
    ),
  );
}

/** ticket: the verification_ticket register returned to this browser (GL-ADR-065). */
export async function verifyEmail(email: string, code: string, ticket: string | null) {
  return unwrap(() =>
    api.post<{ email: string; confirmed: boolean }>(
      "/identity/auth/verify-email",
      { email, code, ticket: ticket ?? "" },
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

/** Confirms the reset code and sets the password the user chose (every device is signed out). */
export async function confirmPasswordReset(email: string, code: string, newPassword: string) {
  return unwrap(() =>
    api.post<{ email: string }>("/identity/auth/confirm-password-reset", {
      email,
      code,
      new_password: newPassword,
    }),
  );
}

export async function getMe(accessToken: string) {
  return unwrap(() =>
    api.get<MeProfile>("/identity/me", {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function patchMe(accessToken: string, body: PatchMeBody) {
  return unwrap(() =>
    api.patch<MeProfile>("/identity/me", body, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function getPreferences(accessToken: string) {
  return unwrap(() =>
    api.get<PreferencesDto>("/identity/me/preferences", {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function patchPreferences(
  accessToken: string,
  body: PatchPreferencesBody,
) {
  return unwrap(() =>
    api.patch<PreferencesDto>("/identity/me/preferences", body, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function getInterests(accessToken: string) {
  return unwrap(() =>
    api.get<InterestsPutResponse>("/identity/me/interests", {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function putInterests(accessToken: string, topicKeys: string[]) {
  return unwrap(() =>
    api.put<InterestsPutResponse>(
      "/identity/me/interests",
      { topic_keys: topicKeys },
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function listBlocks(
  accessToken: string,
  opts?: { limit?: number; cursor?: string },
) {
  const params = new URLSearchParams();
  if (opts?.limit != null) params.set("limit", String(opts.limit));
  if (opts?.cursor) params.set("cursor", opts.cursor);
  const q = params.toString();
  return unwrap(() =>
    api.get<CursorList<BlockListItemDto>>(
      `/identity/me/blocks${q ? `?${q}` : ""}`,
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function createBlock(accessToken: string, body: CreateBlockBody) {
  return unwrap(() =>
    api.post<BlockDto>("/identity/me/blocks", body, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function deleteBlock(accessToken: string, blockedUserId: string) {
  return unwrap(() =>
    api.delete<void>(`/identity/me/blocks/${blockedUserId}`, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function listSessions(
  accessToken: string,
  opts?: { limit?: number; cursor?: string },
) {
  const params = new URLSearchParams();
  if (opts?.limit != null) params.set("limit", String(opts.limit));
  if (opts?.cursor) params.set("cursor", opts.cursor);
  const q = params.toString();
  return unwrap(() =>
    api.get<CursorList<SessionItemDto>>(
      `/identity/me/sessions${q ? `?${q}` : ""}`,
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function requestDeletion(
  accessToken: string,
  idempotencyKey: string,
) {
  return unwrap(() =>
    api.post<DeletionRequestDto>(
      "/identity/me/deletion-requests",
      {},
      {
        headers: {
          ...authHeaders(accessToken),
          "Idempotency-Key": idempotencyKey,
        },
      },
    ),
  );
}

export async function completeOnboarding(accessToken: string) {
  return unwrap(() =>
    api.post<MeProfile>("/identity/me/onboarding/complete", null, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function avatarUploadIntent(
  accessToken: string,
  contentType: string,
  size: number,
) {
  return unwrap(() =>
    api.post<AvatarUploadIntentResponse>(
      "/identity/me/avatar/upload-intent",
      { content_type: contentType, size },
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function avatarComplete(accessToken: string, objectKey: string) {
  return unwrap(() =>
    api.post<MeProfile>(
      "/identity/me/avatar/complete",
      { object_key: objectKey },
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function avatarDicebear(accessToken: string, body: DiceBearBody) {
  return unwrap(() =>
    api.put<MeProfile>("/identity/me/avatar/dicebear", body, {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function avatarAccess(accessToken: string) {
  return unwrap(() =>
    api.get<AvatarAccessResponse>("/identity/me/avatar/access", {
      headers: authHeaders(accessToken),
    }),
  );
}

export async function checkHandleAvailability(
  accessToken: string,
  handle: string,
) {
  return unwrap(() =>
    api.get<{ available: boolean }>("/identity/users/handle-availability", {
      headers: authHeaders(accessToken),
      params: { handle },
    }),
  );
}

export async function listOnboardingTopics(accessToken: string) {
  return unwrap(() =>
    api.get<{ topics: Array<{ key: string; label: string }> }>(
      "/identity/onboarding/topics",
      { headers: authHeaders(accessToken) },
    ),
  );
}

export async function getUserByHandle(accessToken: string, handle: string) {
  return unwrap(() =>
    api.get<MeProfile>(
      `/identity/users/by-handle/${encodeURIComponent(handle)}`,
      { headers: authHeaders(accessToken) },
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

/** Live axios-backed client (onboarding / future Profile live mode). */
export const liveIdentityClient: IdentityClient = {
  getMe,
  patchMe,
  getPreferences,
  patchPreferences,
  getInterests,
  putInterests: (token, body) => putInterests(token, body.topic_keys),
  listBlocks,
  createBlock,
  deleteBlock,
  listSessions,
  requestDeletion,
  avatarUploadIntent,
  avatarComplete,
  avatarDicebear,
  avatarAccess,
};
